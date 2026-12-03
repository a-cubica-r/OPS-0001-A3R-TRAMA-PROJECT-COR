package mcp

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
)

// Imported is one server converted from an agent configuration. Vars lists the
// references the conversion created, never their values.
type Imported struct {
	Name string
	Def  Definition
	Vars []string
}

// FromClaude converts the mcpServers of a .mcp.json document.
func FromClaude(data []byte) ([]Imported, []Invalid, error) {
	var root struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, nil, errors.New("invalid .mcp.json")
	}
	return convertServers(root.MCPServers, parseClaudeServer)
}

// FromOpenCode converts the mcp section of an opencode.json document, both V1
// (mcp.<name>) and V2 (mcp.servers.<name>).
func FromOpenCode(data []byte) ([]Imported, []Invalid, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, nil, errors.New("invalid opencode.json")
	}
	raw, ok := root["mcp"]
	if !ok {
		return nil, nil, nil
	}
	var section map[string]json.RawMessage
	if err := json.Unmarshal(raw, &section); err != nil {
		return nil, nil, errors.New("invalid mcp section")
	}
	servers := section
	if nested, ok := section["servers"]; ok {
		var v2 map[string]json.RawMessage
		if err := json.Unmarshal(nested, &v2); err == nil {
			servers = v2
		}
	}
	return convertServers(servers, parseOpenCodeServer)
}

type serverParser func(string, json.RawMessage) (Imported, error)

func convertServers(servers map[string]json.RawMessage, parse serverParser) ([]Imported, []Invalid, error) {
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)

	var imported []Imported
	var invalid []Invalid
	for _, name := range names {
		if !format.SafeName(name) {
			invalid = append(invalid, Invalid{Name: name, Reason: "invalid server name"})
			continue
		}
		item, err := parse(name, servers[name])
		if err != nil {
			invalid = append(invalid, Invalid{Name: name, Reason: err.Error()})
			continue
		}
		imported = append(imported, item)
	}
	return imported, invalid, nil
}

func parseClaudeServer(name string, raw json.RawMessage) (Imported, error) {
	var value struct {
		Type    string            `json:"type"`
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return Imported{}, errors.New("invalid server object")
	}
	if value.Command != "" || value.Type == "stdio" {
		return buildLocal(name, value.Command, value.Args, value.Env)
	}
	if value.URL != "" {
		return buildRemote(name, value.URL, value.Headers)
	}
	return Imported{}, errors.New("server has neither command nor url")
}

func parseOpenCodeServer(name string, raw json.RawMessage) (Imported, error) {
	var value struct {
		Type        string            `json:"type"`
		Command     json.RawMessage   `json:"command"`
		Args        []string          `json:"args"`
		Environment map[string]string `json:"environment"`
		Env         map[string]string `json:"env"`
		URL         string            `json:"url"`
		Headers     map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return Imported{}, errors.New("invalid server object")
	}
	command, args, err := decodeCommand(value.Command)
	if err != nil {
		return Imported{}, err
	}
	if len(args) == 0 {
		args = value.Args
	}
	if command != "" || value.Type == TypeLocal {
		env := value.Environment
		if len(env) == 0 {
			env = value.Env
		}
		return buildLocal(name, command, args, env)
	}
	if value.URL != "" {
		return buildRemote(name, value.URL, value.Headers)
	}
	return Imported{}, errors.New("server has neither command nor url")
}

func decodeCommand(raw json.RawMessage) (string, []string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil, nil
	}
	var command string
	if err := json.Unmarshal(raw, &command); err == nil {
		return command, nil, nil
	}
	var parts []string
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", nil, errors.New("invalid command")
	}
	if len(parts) == 0 {
		return "", nil, nil
	}
	return parts[0], parts[1:], nil
}

func buildLocal(name, command string, args []string, env map[string]string) (Imported, error) {
	var vars []string
	used := map[string]bool{}
	convertedEnv := convertValues(name, env, used, &vars)
	def := Definition{
		Name:    name,
		Format:  SupportedFormat,
		Type:    TypeLocal,
		Command: command,
		Args:    append([]string(nil), args...),
		Env:     convertedEnv,
		Repos:   []string{"*"},
	}
	if err := def.Validate(); err != nil {
		return Imported{}, err
	}
	return Imported{Name: name, Def: def, Vars: uniqueSorted(vars)}, nil
}

func buildRemote(name, rawURL string, headers map[string]string) (Imported, error) {
	var vars []string
	used := map[string]bool{}
	convertedURL, err := convertURL(name, rawURL, used, &vars)
	if err != nil {
		return Imported{}, err
	}
	def := Definition{
		Name:    name,
		Format:  SupportedFormat,
		Type:    TypeRemote,
		URL:     convertedURL,
		Headers: convertValues(name, headers, used, &vars),
		Repos:   []string{"*"},
	}
	if err := def.Validate(); err != nil {
		return Imported{}, err
	}
	return Imported{Name: name, Def: def, Vars: uniqueSorted(vars)}, nil
}

func convertValues(server string, values map[string]string, used map[string]bool, vars *[]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	converted := make(map[string]string, len(values))
	for _, key := range sortedKeys(values) {
		converted[key] = toReference(server, key, values[key], used, vars)
	}
	return converted
}

// convertURL turns literal credentials in userinfo into references. The rest of
// the URL is kept as written.
func convertURL(server, raw string, used map[string]bool, vars *[]string) (string, error) {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return "", errors.New("missing or invalid url")
	}
	rest := raw[idx+3:]
	end := strings.IndexAny(rest, "/?#")
	authority := rest
	suffix := ""
	if end >= 0 {
		authority = rest[:end]
		suffix = rest[end:]
	}
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		if err := validateURL(raw); err != nil {
			return "", err
		}
		return raw, nil
	}
	userinfo := authority[:at]
	host := authority[at+1:]
	parts := strings.SplitN(userinfo, ":", 2)
	newParts := make([]string, 0, len(parts))
	keys := []string{"USER", "PASSWORD"}
	for i, part := range parts {
		newParts = append(newParts, toReference(server, keys[i], part, used, vars))
	}
	converted := raw[:idx+3] + strings.Join(newParts, ":") + "@" + host + suffix
	if err := validateURL(converted); err != nil {
		return "", err
	}
	return converted, nil
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// FormatVars joins variable names for messages; it never shows a value.
func FormatVars(vars []string) string {
	return strings.Join(vars, ", ")
}
