package materialize

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
)

// WAdapterKeyIgnored reports a key of an adapter settings file that Trama does
// not read. Adapter files may only carry the documented key.
const WAdapterKeyIgnored = "W_ADAPTER_KEY_IGNORED"

// WAdapterInvalid reports an adapter settings file that exists but cannot be
// parsed. It is never merged.
const WAdapterInvalid = "W_ADAPTER_INVALID"

// addAdapterSettings merges the optional permission settings of the loom
// adapters into the generated agent files. Only the documented key is read;
// every other key is ignored with a warning, so an adapter can never change the
// command, the environment, the MCP servers or execute code.
func (m *Manager) addAdapterSettings(d driver.Driver, mode, dest string, entries *[]Entry) ([]Warning, error) {
	switch d.Name {
	case "claude":
		return m.claudeSettings(dest, entries)
	case "opencode":
		return m.openCodePermission(d, mode, dest, entries)
	}
	return nil, nil
}

func (m *Manager) claudeSettings(dest string, entries *[]Entry) ([]Warning, error) {
	values, ok, err := readAdapterSettings(filepath.Join(m.LoomDir, "knowledge", "main", "adapters", "claude", "settings.json"))
	if err != nil {
		return []Warning{{Code: WAdapterInvalid, Params: map[string]string{
			"agent": "claude", "path": "knowledge/main/adapters/claude/settings.json",
		}}}, nil
	}
	if !ok {
		return nil, nil
	}
	warnings, permissions, has := adapterKeys(values, "permissions", "claude")
	if !has {
		return warnings, nil
	}
	content, err := json.MarshalIndent(map[string]json.RawMessage{"permissions": permissions}, "", "  ")
	if err != nil {
		return warnings, err
	}
	content = append(content, '\n')
	*entries = append(*entries, Entry{
		Target:   joinRel(dest, ".claude/settings.json"),
		Kind:     FileKind,
		Strategy: linkfs.Reference,
		Prefer:   []linkfs.Strategy{linkfs.Reference},
		Agent:    "claude",
		Hash:     linkfs.HashBytes(content),
		Content:  content,
	})
	return warnings, nil
}

func (m *Manager) openCodePermission(d driver.Driver, mode, dest string, entries *[]Entry) ([]Warning, error) {
	values, ok, err := readAdapterSettings(filepath.Join(m.LoomDir, "knowledge", "main", "adapters", "opencode", "opencode.json"))
	if err != nil {
		return []Warning{{Code: WAdapterInvalid, Params: map[string]string{
			"agent": "opencode", "path": "knowledge/main/adapters/opencode/opencode.json",
		}}}, nil
	}
	if !ok {
		return nil, nil
	}
	warnings, permission, has := adapterKeys(values, "permission", "opencode")
	if !has {
		return warnings, nil
	}
	target := joinRel(dest, d.Targets[mode][driver.Instructions])
	for i := range *entries {
		if (*entries)[i].Target != target {
			continue
		}
		merged, err := mergeJSONKey((*entries)[i].Content, "permission", permission)
		if err != nil {
			return warnings, err
		}
		(*entries)[i].Content = merged
		(*entries)[i].Hash = linkfs.HashBytes(merged)
		return warnings, nil
	}
	return warnings, nil
}

// readAdapterSettings reads an optional adapter JSON file. A missing file or a
// non-regular one yields ok=false. A file that exists but is not valid JSON is
// an error so the caller can report W_ADAPTER_INVALID.
func readAdapterSettings(path string) (map[string]json.RawMessage, bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if !info.Mode().IsRegular() || linkfs.IsLink(info) {
		return nil, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, false, err
	}
	return values, true, nil
}

// adapterKeys keeps one allowed key and warns about every other top-level key.
func adapterKeys(values map[string]json.RawMessage, allowed, agent string) ([]Warning, json.RawMessage, bool) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var warnings []Warning
	for _, key := range keys {
		if key == allowed {
			continue
		}
		warnings = append(warnings, Warning{Code: WAdapterKeyIgnored,
			Params: map[string]string{"agent": agent, "key": key}})
	}
	value, ok := values[allowed]
	return warnings, value, ok
}

// mergeJSONKey adds or replaces one top-level key of a generated JSON file.
func mergeJSONKey(content []byte, key string, value json.RawMessage) ([]byte, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(content, &root); err != nil {
		return nil, err
	}
	root[key] = value
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
