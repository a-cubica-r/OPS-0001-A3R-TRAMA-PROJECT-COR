package ops

import (
	"os"
	"path/filepath"
	"sort"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/builtin"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// BuiltinStatus is one row of project :builtins and project :doctor.
type BuiltinStatus struct {
	Name        string
	Version     string
	Description string
	Disabled    bool
	Overridden  bool
}

// ListBuiltins reports every embedded command and its personal/loom state.
func ListBuiltins(root string) ([]BuiltinStatus, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return nil, err
	}
	st, err := loadState(dir)
	if err != nil {
		return nil, err
	}
	disabled := map[string]bool{}
	for _, name := range st.BuiltinsDisabled {
		disabled[name] = true
	}
	commands, err := builtin.List()
	if err != nil {
		return nil, err
	}
	loomCommands := filepath.Join(dir, "loom", "knowledge", "main", "commands")
	out := make([]BuiltinStatus, 0, len(commands))
	for _, command := range commands {
		overridden := false
		for _, candidate := range []string{command.FileName, command.Name + ".md"} {
			if _, err := os.Stat(filepath.Join(loomCommands, candidate)); err == nil {
				overridden = true
				break
			}
		}
		out = append(out, BuiltinStatus{
			Name: command.Name, Version: command.Version, Description: command.Description,
			Disabled: disabled[command.Name], Overridden: overridden,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// SetBuiltinEnabled records the personal opt-out and re-materializes the agents.
func SetBuiltinEnabled(r gitx.Runner, root, name string, enable bool, policy urlnorm.Policy) (BuiltinStatus, ProjectLinkResult, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return BuiltinStatus{}, ProjectLinkResult{}, err
	}
	commands, err := builtin.List()
	if err != nil {
		return BuiltinStatus{}, ProjectLinkResult{}, err
	}
	found := false
	for _, command := range commands {
		if command.Name == name {
			found = true
			break
		}
	}
	if !found {
		return BuiltinStatus{}, ProjectLinkResult{}, failure.New(failure.CodeCLIInvalidValue,
			"error.cli.invalid_value", map[string]string{"flag": "--disable/--enable", "value": name})
	}
	st, err := loadState(dir)
	if err != nil {
		return BuiltinStatus{}, ProjectLinkResult{}, err
	}
	disabled := map[string]bool{}
	for _, item := range st.BuiltinsDisabled {
		disabled[item] = true
	}
	if enable {
		delete(disabled, name)
	} else {
		disabled[name] = true
	}
	st.BuiltinsDisabled = make([]string, 0, len(disabled))
	for item := range disabled {
		st.BuiltinsDisabled = append(st.BuiltinsDisabled, item)
	}
	sort.Strings(st.BuiltinsDisabled)
	if err := saveState(dir, st); err != nil {
		return BuiltinStatus{}, ProjectLinkResult{}, err
	}
	linked, err := LinkProject(r, ProjectLinkOptions{
		Root: dir, URLPolicy: policy, SkipMissing: true, TolerateMissingRepos: true,
	})
	if err != nil {
		return BuiltinStatus{}, linked, err
	}
	statuses, err := ListBuiltins(dir)
	if err != nil {
		return BuiltinStatus{}, linked, err
	}
	for _, status := range statuses {
		if status.Name == name {
			return status, linked, nil
		}
	}
	return BuiltinStatus{Name: name, Disabled: !enable}, linked, nil
}
