// Package mcp defines the canonical MCP server file of the loom, its strict
// validation, its translation to each agent and the conversion of an existing
// agent configuration into canonical files. It never runs an MCP command.
package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
)

// Supported types.
const (
	TypeLocal  = "local"
	TypeRemote = "remote"
)

// SupportedFormat is the only canonical format understood by 1.1.
const SupportedFormat = 1

// LoomToken is the reserved reference that is resolved to the absolute loom
// path when a local server is materialized. It is only valid in command and
// args.
const LoomToken = "${TRAMA_LOOM}"

// LoomRef is the reference name of LoomToken.
const LoomRef = "TRAMA_LOOM"

// Supported operating systems of the optional os filter.
const (
	OSWindows = "windows"
	OSLinux   = "linux"
)

var (
	refPattern = regexp.MustCompile(`^\$\{([A-Z_][A-Z0-9_]*)\}$`)
	envRef     = regexp.MustCompile(`\{env:([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// Definition is one canonical MCP server. Name is the file name and is never
// stored in the JSON.
type Definition struct {
	Name     string                     `json:"-"`
	Format   int                        `json:"format"`
	Type     string                     `json:"type"`
	Command  string                     `json:"command,omitempty"`
	Args     []string                   `json:"args,omitempty"`
	Env      map[string]string          `json:"env,omitempty"`
	URL      string                     `json:"url,omitempty"`
	Headers  map[string]string          `json:"headers,omitempty"`
	OS       []string                   `json:"os,omitempty"`
	Repos    []string                   `json:"repos"`
	Claude   map[string]json.RawMessage `json:"claude,omitempty"`
	OpenCode map[string]json.RawMessage `json:"opencode,omitempty"`
}

// Invalid is one canonical file that was skipped.
type Invalid struct {
	Name   string
	Reason string
}

// TrustRequest is what the trust prompt needs to show; it never contains a
// referenced value.
type TrustRequest struct {
	Name    string
	Command string
	Args    []string
	Vars    []string
}

// Confirmer asks the member whether a local server is trusted. It is injected;
// Trama never reads the terminal in tests.
type Confirmer func(TrustRequest) (bool, error)

// Parse reads one canonical definition. Unknown fields, a newer format and any
// rule of SPEC §17.2 make it invalid.
func Parse(data []byte) (Definition, error) {
	var d Definition
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Definition{}, invalidReason(err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Definition{}, errors.New("trailing data after the JSON object")
	}
	if err := d.Validate(); err != nil {
		return Definition{}, err
	}
	return d, nil
}

func invalidReason(err error) error {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return fmt.Errorf("invalid value for %q", typeErr.Field)
	}
	return fmt.Errorf("invalid JSON")
}

// Validate checks the type-specific fields, the references and the repo list.
func (d *Definition) Validate() error {
	if d.Format <= 0 {
		return errors.New("missing format")
	}
	if d.Format > SupportedFormat {
		return fmt.Errorf("unsupported format %d", d.Format)
	}
	if err := validateOS(d.OS); err != nil {
		return err
	}
	switch d.Type {
	case TypeLocal:
		if d.URL != "" || len(d.Headers) > 0 {
			return errors.New("a local server cannot have url or headers")
		}
		if strings.TrimSpace(d.Command) == "" || hasControl(d.Command) {
			return errors.New("missing command")
		}
		for _, arg := range d.Args {
			if hasControl(arg) {
				return errors.New("invalid argument")
			}
		}
		if err := validateRefs(d.Env); err != nil {
			return err
		}
	case TypeRemote:
		if d.Command != "" || len(d.Args) > 0 || len(d.Env) > 0 {
			return errors.New("a remote server cannot have command, args or env")
		}
		if err := validateURL(d.URL); err != nil {
			return err
		}
		if err := validateRefs(d.Headers); err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid type %q", d.Type)
	}

	if len(d.Repos) == 0 {
		d.Repos = []string{"*"}
	}
	seen := map[string]bool{}
	for _, repo := range d.Repos {
		if repo != "*" && !format.SafeName(repo) {
			return fmt.Errorf("invalid repository name %q", repo)
		}
		if seen[repo] {
			return fmt.Errorf("duplicate repository %q", repo)
		}
		seen[repo] = true
	}
	if len(d.Repos) > 1 && seen["*"] {
		return errors.New("the wildcard repository cannot be combined with names")
	}

	if err := validateOverrides("claude", d.Claude); err != nil {
		return err
	}
	return validateOverrides("opencode", d.OpenCode)
}

// allowedOverride lists the only keys an agent override may carry. They never
// change the command, its arguments, the environment, the URL or the headers.
func allowedOverride(agent, key string) bool {
	switch agent {
	case "claude":
		return key == "timeout"
	case "opencode":
		return key == "timeout" || key == "enabled" || key == "disabled" || key == "oauth"
	}
	return false
}

func validateOverrides(agent string, values map[string]json.RawMessage) error {
	if agent == "opencode" {
		_, hasEnabled := values["enabled"]
		_, hasDisabled := values["disabled"]
		if hasEnabled && hasDisabled {
			return errors.New("opencode overrides cannot use enabled and disabled together")
		}
	}
	for key, raw := range values {
		if key == "" || hasControl(key) {
			return errors.New("invalid agent override key")
		}
		if !allowedOverride(agent, key) {
			return fmt.Errorf("override %q is not allowed for %s", key, agent)
		}
		switch key {
		case "timeout":
			if err := validateTimeout(raw); err != nil {
				return err
			}
		case "enabled", "disabled":
			if err := validateBool(raw); err != nil {
				return fmt.Errorf("override %q must be a boolean", key)
			}
		case "oauth":
			if err := validateOAuth(raw); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateTimeout(raw json.RawMessage) error {
	if isJSONNull(raw) {
		return errors.New("override \"timeout\" must be a number")
	}
	var number float64
	if err := json.Unmarshal(raw, &number); err != nil {
		return errors.New("override \"timeout\" must be a number")
	}
	if number < 0 {
		return errors.New("override \"timeout\" must not be negative")
	}
	return nil
}

func validateBool(raw json.RawMessage) error {
	if isJSONNull(raw) {
		return errors.New("override must be a boolean")
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return errors.New("override must be a boolean")
	}
	return nil
}

// validateOAuth accepts false, an empty object, or an object whose string
// values are all ${NAME} references, except scope, which may be literal.
func validateOAuth(raw json.RawMessage) error {
	if isJSONNull(raw) {
		return errors.New("override \"oauth\" must be false or an object")
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return errors.New("override \"oauth\" is not valid JSON")
	}
	switch typed := value.(type) {
	case bool:
		if typed {
			return errors.New("override \"oauth\" must be false or an object")
		}
		return nil
	case map[string]any:
		for key, item := range typed {
			if key == "" || hasControl(key) {
				return errors.New("invalid oauth key")
			}
			text, ok := item.(string)
			if !ok {
				return fmt.Errorf("oauth value for %q must be a string", key)
			}
			if key == "scope" {
				if hasControl(text) {
					return errors.New("invalid oauth scope")
				}
				continue
			}
			if !isRef(text) {
				return fmt.Errorf("oauth value for %q must be a ${NAME} reference", key)
			}
			if name, _ := RefName(text); name == LoomRef {
				return fmt.Errorf("%s is only allowed in command and args", LoomToken)
			}
		}
		return nil
	default:
		return errors.New("override \"oauth\" must be false or an object")
	}
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

func validateOS(values []string) error {
	seen := map[string]bool{}
	for _, value := range values {
		if value != OSWindows && value != OSLinux {
			return fmt.Errorf("unsupported os %q", value)
		}
		if seen[value] {
			return fmt.Errorf("duplicate os %q", value)
		}
		seen[value] = true
	}
	return nil
}

// AppliesToOS reports whether the definition applies to goos. An empty filter
// means every system.
func (d Definition) AppliesToOS(goos string) bool {
	if len(d.OS) == 0 {
		return true
	}
	for _, value := range d.OS {
		if value == goos {
			return true
		}
	}
	return false
}

func validateRefs(values map[string]string) error {
	for key, value := range values {
		if key == "" || hasControl(key) {
			return errors.New("invalid variable name")
		}
		if name, ok := RefName(value); ok && name == LoomRef {
			return fmt.Errorf("%s is only allowed in command and args", LoomToken)
		}
		if !isRef(value) {
			if strings.Contains(value, "${") {
				return fmt.Errorf("%q is not a ${NAME} reference", key)
			}
			return fmt.Errorf("%q has a literal value; only ${NAME} references are allowed", key)
		}
	}
	return nil
}

// IsRef reports whether value is exactly one ${NAME} reference.
func IsRef(value string) bool { return isRef(value) }

func isRef(value string) bool { return refPattern.MatchString(value) }

func RefName(value string) (string, bool) {
	match := refPattern.FindStringSubmatch(value)
	if match == nil {
		return "", false
	}
	return match[1], true
}

// References returns the sorted unique variables any part of the definition
// needs, without their values.
func (d Definition) References() []string {
	seen := map[string]bool{}
	for _, values := range []map[string]string{d.Env, d.Headers} {
		for _, value := range values {
			if name, ok := RefName(value); ok {
				seen[name] = true
			}
		}
	}
	for _, name := range urlRefs(d.URL) {
		seen[name] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AppliesTo reports whether the definition reaches repo.
func (d Definition) AppliesTo(repo string) bool {
	for _, name := range d.Repos {
		if name == "*" || name == repo {
			return true
		}
	}
	return false
}

// AppliesToAny reports whether the definition reaches at least one known repo.
func (d Definition) AppliesToAny(known map[string]bool) bool {
	for _, name := range d.Repos {
		if name == "*" {
			return true
		}
		if known[name] {
			return true
		}
	}
	return false
}

// TrustHash is the personal approval of a local server: type, command, args and
// the normalized agent overrides. Any change asks again.
func TrustHash(d Definition) string {
	value := struct {
		Type     string         `json:"type"`
		Command  string         `json:"command"`
		Args     []string       `json:"args"`
		Claude   map[string]any `json:"claude,omitempty"`
		OpenCode map[string]any `json:"opencode,omitempty"`
	}{
		Type:     d.Type,
		Command:  d.Command,
		Args:     d.Args,
		Claude:   normalizeOverrides(d.Claude),
		OpenCode: normalizeOverrides(d.OpenCode),
	}
	data, _ := json.Marshal(value)
	return linkfs.HashBytes(data)
}

// normalizeOverrides decodes the raw values so JSON map keys are sorted when
// the hash payload is marshalled.
func normalizeOverrides(values map[string]json.RawMessage) map[string]any {
	if len(values) == 0 {
		return nil
	}
	normalized := make(map[string]any, len(values))
	for key, raw := range values {
		var value any
		if err := json.Unmarshal(raw, &value); err == nil {
			normalized[key] = value
		}
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

// ResolveLoom returns a copy of d with the reserved ${TRAMA_LOOM} reference
// replaced by loomDir in command and args. The trust hash always uses the
// unresolved text.
func ResolveLoom(d Definition, loomDir string) Definition {
	if !strings.Contains(d.Command, LoomToken) && !hasLoomToken(d.Args) {
		return d
	}
	d.Command = strings.ReplaceAll(d.Command, LoomToken, loomDir)
	if len(d.Args) > 0 {
		args := make([]string, len(d.Args))
		for i, arg := range d.Args {
			args[i] = strings.ReplaceAll(arg, LoomToken, loomDir)
		}
		d.Args = args
	}
	return d
}

func hasLoomToken(values []string) bool {
	for _, value := range values {
		if strings.Contains(value, LoomToken) {
			return true
		}
	}
	return false
}

// Marshal renders one canonical file with its final newline.
func Marshal(d Definition) ([]byte, error) {
	if d.Format == 0 {
		d.Format = SupportedFormat
	}
	if len(d.Repos) == 0 {
		d.Repos = []string{"*"}
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Load reads every canonical file of dir. Invalid files are returned apart and
// never fail the caller. Symlinks and non-regular files are ignored.
func Load(dir string) ([]Definition, []Invalid, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	var defs []Definition
	var invalid []Invalid
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(path.Ext(entry.Name()), ".json") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), path.Ext(entry.Name()))
		if !format.SafeName(name) {
			invalid = append(invalid, Invalid{Name: entry.Name(), Reason: "invalid server name"})
			continue
		}
		info, err := os.Lstat(filepath.Join(dir, entry.Name()))
		if err != nil || !info.Mode().IsRegular() || linkfs.IsLink(info) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			invalid = append(invalid, Invalid{Name: name, Reason: "unreadable file"})
			continue
		}
		def, err := Parse(data)
		if err != nil {
			invalid = append(invalid, Invalid{Name: name, Reason: err.Error()})
			continue
		}
		def.Name = name
		defs = append(defs, def)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Name < defs[j].Name })
	sort.Slice(invalid, func(i, j int) bool { return invalid[i].Name < invalid[j].Name })
	return defs, invalid, nil
}

// HasLiteralSecret reports whether data has a literal value in env or headers,
// or literal credentials in its URL. It is the check loom :push applies; it
// never prints the value.
func HasLiteralSecret(data []byte) bool {
	var loose struct {
		Env      map[string]string          `json:"env"`
		Headers  map[string]string          `json:"headers"`
		URL      string                     `json:"url"`
		Claude   map[string]json.RawMessage `json:"claude"`
		OpenCode map[string]json.RawMessage `json:"opencode"`
	}
	if err := json.Unmarshal(data, &loose); err != nil {
		return false
	}
	for _, values := range []map[string]string{loose.Env, loose.Headers} {
		for _, value := range values {
			if !isRef(value) {
				return true
			}
		}
	}
	if hasLiteralUserinfo(loose.URL) {
		return true
	}
	return hasLiteralOverrideSecret(loose.OpenCode)
}

// hasLiteralOverrideSecret reports a literal oauth text value inside an
// opencode override. scope may be literal; everything else must be a reference.
func hasLiteralOverrideSecret(overrides map[string]json.RawMessage) bool {
	raw, ok := overrides["oauth"]
	if !ok {
		return false
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		return !isRef(typed)
	case map[string]any:
		for key, item := range typed {
			if key == "scope" {
				continue
			}
			text, ok := item.(string)
			if ok && !isRef(text) {
				return true
			}
		}
	}
	return false
}

// HasMCPRoot reports whether an OpenCode JSON document has an mcp section.
func HasMCPRoot(data []byte) bool {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return false
	}
	_, ok := root["mcp"]
	return ok
}

// StripOpenCodeMCP removes the mcp section from an OpenCode JSON document and
// returns the rest. It reports whether a section was present.
func StripOpenCodeMCP(data []byte) ([]byte, bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return data, false, nil
	}
	if _, ok := root["mcp"]; !ok {
		return data, false, nil
	}
	delete(root, "mcp")
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return data, true, err
	}
	return append(out, '\n'), true, nil
}

func hasLiteralUserinfo(raw string) bool {
	_, _, userinfo, has := splitURL(raw)
	if !has {
		return false
	}
	for _, part := range strings.SplitN(userinfo, ":", 2) {
		if !isRef(part) {
			return true
		}
	}
	return false
}

// splitURL returns scheme, host and userinfo of an http(s) URL without using
// net/url, which rejects unescaped ${NAME}.
func splitURL(raw string) (scheme, host, userinfo string, hasUser bool) {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return "", "", "", false
	}
	scheme = strings.ToLower(raw[:idx])
	rest := raw[idx+3:]
	end := strings.IndexAny(rest, "/?#")
	authority := rest
	if end >= 0 {
		authority = rest[:end]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		userinfo = authority[:at]
		authority = authority[at+1:]
		hasUser = true
	}
	return scheme, authority, userinfo, hasUser
}

func validateURL(raw string) error {
	scheme, host, userinfo, hasUser := splitURL(raw)
	if scheme == "" || host == "" {
		return errors.New("missing or invalid url")
	}
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported url scheme %q", scheme)
	}
	if hasControl(raw) || strings.ContainsAny(host, " \t") {
		return errors.New("invalid url")
	}
	if hasUser {
		for _, part := range strings.SplitN(userinfo, ":", 2) {
			if name, ok := RefName(part); ok && name == LoomRef {
				return fmt.Errorf("%s is only allowed in command and args", LoomToken)
			}
			if !isRef(part) {
				return errors.New("url credentials must be ${NAME} references")
			}
		}
	}
	return nil
}

func urlRefs(raw string) []string {
	_, _, userinfo, has := splitURL(raw)
	if !has {
		return nil
	}
	var refs []string
	for _, part := range strings.SplitN(userinfo, ":", 2) {
		if name, ok := RefName(part); ok {
			refs = append(refs, name)
		}
	}
	return refs
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7F {
			return true
		}
	}
	return false
}

// VarName derives the reference name of an imported value:
// <SERVER>_<KEY>, upper case, non-alphanumerics as underscores, never starting
// with a digit.
func VarName(server, key string) string {
	raw := strings.ToUpper(server + "_" + key)
	var b strings.Builder
	lastUnderscore := false
	for _, r := range raw {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastUnderscore = false
		case r == '_':
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
		default:
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
		}
	}
	value := strings.Trim(b.String(), "_")
	if value == "" {
		value = "MCP"
	}
	if value[0] >= '0' && value[0] <= '9' {
		value = "MCP_" + value
	}
	return value
}

// uniqueVar keeps the generated names distinct inside one server.
func uniqueVar(base string, used map[string]bool) string {
	name := base
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	used[name] = true
	return name
}

// toReference converts one literal imported value into a ${NAME} reference.
func toReference(server, key, value string, used map[string]bool, vars *[]string) string {
	if IsRef(value) {
		return value
	}
	if match := envRef.FindStringSubmatch(value); match != nil {
		return "${" + match[1] + "}"
	}
	name := uniqueVar(VarName(server, key), used)
	*vars = append(*vars, name)
	return "${" + name + "}"
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
