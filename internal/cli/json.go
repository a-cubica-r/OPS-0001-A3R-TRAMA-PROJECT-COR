package cli

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

type jsonError struct {
	Code    string            `json:"code"`
	Params  map[string]string `json:"params,omitempty"`
	Message string            `json:"message"`
}

type jsonWarning struct {
	Code    string            `json:"code"`
	Params  map[string]string `json:"params,omitempty"`
	Message string            `json:"message"`
}

type jsonEnvelope struct {
	Schema   int           `json:"schema"`
	OK       bool          `json:"ok"`
	Command  string        `json:"command"`
	Data     any           `json:"data,omitempty"`
	Error    *jsonError    `json:"error,omitempty"`
	Warnings []jsonWarning `json:"warnings"`
}

type versionData struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

type projectNewData struct {
	Root             string `json:"root"`
	Loom             string `json:"loom"`
	RemoteConfigured bool   `json:"remote_configured"`
}

type repoFetchData struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Cloned bool   `json:"cloned"`
	Error  string `json:"error,omitempty"`
}

type projectJoinData struct {
	Root        string          `json:"root"`
	Destination string          `json:"destination"`
	Loom        string          `json:"loom"`
	Repos       []repoFetchData `json:"repos"`
}

type linkData struct {
	Agents  int `json:"agents"`
	Entries int `json:"entries"`
}

type statusRepoData struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
}

type statusAgentData struct {
	Name    string `json:"name"`
	OK      int    `json:"ok"`
	Missing int    `json:"missing"`
	Edited  int    `json:"edited"`
	Broken  int    `json:"broken"`
}

type projectStatusData struct {
	Branch string            `json:"branch"`
	Dirty  bool              `json:"dirty"`
	Repos  []statusRepoData  `json:"repos"`
	Agents []statusAgentData `json:"agents"`
}

type doctorVersionData struct {
	Name   string `json:"name"`
	Found  string `json:"found"`
	Status string `json:"status"`
}

type doctorFindingData struct {
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
}

type doctorData struct {
	LinkDir  bool                `json:"link_dir"`
	LinkFile bool                `json:"link_file"`
	Versions []doctorVersionData `json:"versions"`
	Builtins []builtinData       `json:"builtins"`
	Findings []doctorFindingData `json:"findings"`
}

type builtinData struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Disabled    bool   `json:"disabled"`
	Overridden  bool   `json:"overridden"`
}

type builtinToggleData struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Enabled  bool   `json:"enabled"`
	Agents   int    `json:"agents"`
	Entries  int    `json:"entries"`
}

type migrateFileData struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

type migrateData struct {
	Backup         string            `json:"backup,omitempty"`
	Files          []migrateFileData `json:"files"`
	Migrated       int               `json:"migrated"`
	UpToDate       bool              `json:"up_to_date"`
	Agents         int               `json:"agents"`
	Entries        int               `json:"entries"`
	NetworkPending bool              `json:"network_pending"`
}

type repoData struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Branch  string `json:"branch,omitempty"`
	URL     string `json:"url,omitempty"`
	Clone   bool   `json:"clone,omitempty"`
	Adopted bool   `json:"adopted,omitempty"`
	Kept    bool   `json:"clone_kept,omitempty"`
	Removed bool   `json:"pointer_removed,omitempty"`
}

type repoCheckData struct {
	OK    bool                  `json:"ok"`
	Repos []repoCheckStatusData `json:"repos"`
}

type repoCheckStatusData struct {
	Name   string `json:"name"`
	Branch string `json:"branch"`
	State  string `json:"state"`
	Loom   string `json:"loom,omitempty"`
}

type agentData struct {
	Name     string   `json:"name"`
	Mode     string   `json:"mode,omitempty"`
	Repos    []string `json:"repos,omitempty"`
	Declared bool     `json:"declared"`
	Active   bool     `json:"active"`
}

type skillData struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"`
	Ref      string   `json:"ref,omitempty"`
	Selected bool     `json:"selected"`
	Agents   []string `json:"agents"`
}

type skillUpdateData struct {
	ID        string `json:"id"`
	Source    string `json:"source,omitempty"`
	OldCommit string `json:"old_commit,omitempty"`
	NewCommit string `json:"new_commit,omitempty"`
	Ref       string `json:"ref,omitempty"`
	Changed   bool   `json:"changed"`
	Pinned    bool   `json:"pinned"`
	UpToDate  bool   `json:"up_to_date"`
	Agents    int    `json:"agents"`
	Entries   int    `json:"entries"`
}

type mcpData struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	OS         []string `json:"os,omitempty"`
	Repos      []string `json:"repos"`
	Target     string   `json:"target"`
	References []string `json:"references"`
	Trusted    bool     `json:"trusted"`
	Disabled   bool     `json:"disabled"`
	Agents     []string `json:"agents"`
}

type mcpToggleData struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Enabled  bool   `json:"enabled"`
	Agents   int    `json:"agents"`
	Entries  int    `json:"entries"`
}

type loomPushData struct {
	Changes   []string `json:"changes"`
	Subject   string   `json:"subject"`
	Branch    string   `json:"branch"`
	Remote    string   `json:"remote,omitempty"`
	Committed bool     `json:"committed"`
	Pushed    bool     `json:"pushed"`
	UpToDate  bool     `json:"up_to_date"`
}

type loomPullData struct {
	Branch       string   `json:"branch"`
	Updated      bool     `json:"updated"`
	UpToDate     bool     `json:"up_to_date"`
	Agents       int      `json:"agents"`
	Entries      int      `json:"entries"`
	NewRepos     []string `json:"new_repos"`
	RemovedRepos []string `json:"removed_repos"`
}

type loomRelocateData struct {
	URL     string   `json:"url"`
	From    string   `json:"from,omitempty"`
	Repos   []string `json:"repos"`
	Missing []string `json:"missing"`
	Changed bool     `json:"changed"`
	DryRun  bool     `json:"dry_run"`
}

type repoRelocateData struct {
	Name    string `json:"name"`
	OldURL  string `json:"old_url"`
	NewURL  string `json:"new_url"`
	Clone   bool   `json:"clone"`
	Changed bool   `json:"changed"`
}

type importEntryData struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Action string `json:"action"`
}

type importLedgerEntryData struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	ImportedAt string `json:"imported_at"`
	Status     string `json:"status"`
	File       string `json:"file"`
}

type settleData struct {
	Path    string `json:"path,omitempty"`
	All     bool   `json:"all"`
	Settled int    `json:"settled"`
}

type importData struct {
	Source     string            `json:"source"`
	Copied     int               `json:"copied"`
	Identical  int               `json:"identical"`
	Conflicts  int               `json:"conflicts"`
	Excluded   int               `json:"excluded"`
	Skills     int               `json:"skills"`
	MCP        []string          `json:"mcp"`
	MCPVars    []string          `json:"mcp_vars"`
	Cleanup    []string          `json:"cleanup"`
	Committed  bool              `json:"cleanup_commit"`
	PushReason string            `json:"push_skipped,omitempty"`
	DryRun     bool              `json:"dry_run"`
	Plan       []importEntryData `json:"plan,omitempty"`
}

type configLangData struct {
	Lang   string `json:"lang"`
	Origin string `json:"origin,omitempty"`
	Saved  bool   `json:"saved"`
}

// writeJSONEnvelope writes one envelope and returns the exit code.
func writeJSONEnvelope(stdout io.Writer, ok bool, command string, data any, err error, lang string, warnings []jsonWarning) int {
	env := jsonEnvelope{Schema: 1, OK: ok, Command: command, Data: data, Warnings: warnings}
	code := 0
	if err != nil {
		env.Error = toJSONError(lang, err)
		code = 1
		var ferr *failure.Error
		if errors.As(err, &ferr) {
			code = exitCode(ferr)
		}
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	if encodeErr := encoder.Encode(env); encodeErr != nil {
		return 1
	}
	return code
}

// runJSON handles every command in JSON mode. It writes one object to stdout
// and nothing to stderr.
func runJSON(inv grammar.Invocation, lang string, dir string, dirErr, loadErr error, configPath string, cfg config.Config, origin config.Origin, stdout io.Writer, policy urlnorm.Policy) int {
	command := jsonCommand(inv)
	write := func(ok bool, data any, err error, warnings []jsonWarning) int {
		env := jsonEnvelope{Schema: 1, OK: ok, Command: command, Data: data, Warnings: warnings}
		code := 0
		if err != nil {
			env.Error = toJSONError(lang, err)
			code = 1
			var ferr *failure.Error
			if errors.As(err, &ferr) {
				code = exitCode(ferr)
			}
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetEscapeHTML(false)
		if encodeErr := encoder.Encode(env); encodeErr != nil {
			return 1
		}
		return code
	}
	fail := func(err error) int { return write(false, nil, err, nil) }

	if inv.Global.Version {
		return write(true, versionData{
			Version: version.Version, Commit: version.Commit, Date: version.Date,
			Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		}, nil, nil)
	}
	if inv.Subject == "" || len(inv.Actions) == 0 {
		return write(true, map[string]any{}, nil, nil)
	}
	action := inv.Actions[0]

	// project :new and :join work outside a project.
	if inv.Subject == "project" && (action.Name == "new" || action.Name == "join") {
		runner, err := gitx.New(os.Environ)
		if err != nil {
			return fail(err)
		}
		cwd, _ := os.Getwd()
		if action.Name == "new" {
			created, err := ops.NewProject(runner, ops.ProjectNewOptions{
				Name: *action.Arg, Dir: cwd, LoomRemote: action.Mod("loom-remote"), Version: version.Version, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, projectNewData{Root: created.Root, Loom: created.Loom, RemoteConfigured: created.RemoteConfigured}, nil, nil)
		}
		dirPath := action.Mod("dir")
		if !filepath.IsAbs(dirPath) {
			dirPath = filepath.Join(cwd, dirPath)
		}
		joined, err := ops.JoinProject(runner, ops.JoinProjectOptions{
			URL: *action.Arg, Dir: dirPath, From: action.Mod("from"), Version: version.Version, URLPolicy: policy,
		})
		if err != nil {
			return fail(err)
		}
		data := projectJoinData{Root: joined.Root, Destination: joined.Root, Loom: joined.Loom}
		var warnings []jsonWarning
		failed := false
		for _, repo := range joined.Repos {
			item := repoFetchData{Name: repo.Name, Path: repo.Path, Cloned: repo.Cloned}
			if repo.Err != nil {
				item.Error = toJSONError(lang, repo.Err).Message
				warnings = append(warnings, jsonWarning{Code: "E_REPO_FETCH_FAILED", Message: item.Error})
				failed = true
			}
			data.Repos = append(data.Repos, item)
		}
		code := write(true, data, nil, warnings)
		if failed {
			return 1
		}
		return code
	}

	switch inv.Subject {
	case "project":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		if root == "" {
			return fail(err)
		}
		switch action.Name {
		case "status":
			status, err := ops.StatusProject(runner, root, policy)
			if err != nil {
				return fail(err)
			}
			data := projectStatusData{Branch: status.Branch, Dirty: status.Dirty}
			for _, repo := range status.Repos {
				data.Repos = append(data.Repos, statusRepoData{Name: repo.Name, Present: repo.Present})
			}
			for _, agent := range status.Agents {
				data.Agents = append(data.Agents, statusAgentData{
					Name: agent.Name, OK: agent.OK, Missing: agent.Missing, Edited: agent.Edited, Broken: agent.Broken,
				})
			}
			return write(true, data, nil, pendingWarnings(lang, root))
		case "doctor":
			report, err := ops.Doctor(runner, ops.DoctorOptions{Root: root, ConfigPath: configPath, URLPolicy: policy, Probe: doctorProbe, EnvValue: os.LookupEnv, GOOS: runtime.GOOS})
			if err != nil {
				return fail(err)
			}
			data := doctorData{LinkDir: report.LinkDir, LinkFile: report.LinkFile}
			for _, item := range report.Versions {
				data.Versions = append(data.Versions, doctorVersionData{Name: item.Name, Found: item.Found, Status: item.Status})
			}
			for _, item := range report.Builtins {
				data.Builtins = append(data.Builtins, builtinData{Name: item.Name, Version: item.Version,
					Disabled: item.Disabled, Overridden: item.Overridden})
			}
			for _, finding := range report.Findings {
				data.Findings = append(data.Findings, doctorFindingData{Code: finding.Code, Params: finding.Params})
			}
			return write(true, data, nil, nil)
		case "link":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.LinkProject(runner, ops.ProjectLinkOptions{Root: root, Missing: action.Mod("missing"), URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, linkData{Agents: result.Agents, Entries: result.Entries}, nil, materializeWarnings(lang, result.Warnings))
		case "unlink":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.UnlinkProject(runner, root)
			if err != nil {
				return fail(err)
			}
			return write(true, linkData{Agents: result.Agents}, nil, materializeWarnings(lang, result.Warnings))
		case "migrate":
			result, err := ops.MigrateProject(runner, ops.MigrateOptions{
				Root: root, DryRun: action.Mod("dry-run") == "true", URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			data := migrateData{Backup: result.Backup, Migrated: result.Migrated, UpToDate: result.UpToDate, Agents: result.Agents, Entries: result.Entries, NetworkPending: result.NetworkPending}
			for _, file := range result.Files {
				data.Files = append(data.Files, migrateFileData{Kind: file.Kind, Path: file.Path, From: file.From, To: file.To})
			}
			warnings := materializeWarnings(lang, result.Warnings)
			warnings = append(warnings, pushWarningsJSON(lang, result.PushWarnings)...)
			return write(true, data, nil, warnings)
		case "builtins":
			disable, hasDisable := action.Modifiers["disable"]
			enable, hasEnable := action.Modifiers["enable"]
			if hasDisable && hasEnable {
				return fail(failure.New(failure.CodeCLIFlagConflict, "error.cli.flag_conflict", nil))
			}
			if hasDisable || hasEnable {
				if err := migrate.EnsureNoPending(root); err != nil {
					return fail(err)
				}
				name := disable
				if hasEnable {
					name = enable
				}
				status, linked, err := ops.SetBuiltinEnabled(runner, root, name, hasEnable, policy)
				if err != nil {
					return fail(err)
				}
				return write(true, builtinToggleData{Name: status.Name, Disabled: status.Disabled, Enabled: !status.Disabled,
					Agents: linked.Agents, Entries: linked.Entries}, nil, materializeWarnings(lang, linked.Warnings))
			}
			statuses, err := ops.ListBuiltins(root)
			if err != nil {
				return fail(err)
			}
			var data []builtinData
			for _, status := range statuses {
				data = append(data, builtinData{Name: status.Name, Version: status.Version, Description: status.Description,
					Disabled: status.Disabled, Overridden: status.Overridden})
			}
			return write(true, data, nil, nil)
		case "new":
			cwd, _ := os.Getwd()
			created, err := ops.NewProject(runner, ops.ProjectNewOptions{
				Name: *action.Arg, Dir: cwd, LoomRemote: action.Mod("loom-remote"), Version: version.Version, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, projectNewData{Root: created.Root, Loom: created.Loom, RemoteConfigured: created.RemoteConfigured}, nil, nil)
		case "join":
			cwd, _ := os.Getwd()
			dirPath := action.Mod("dir")
			if !filepath.IsAbs(dirPath) {
				dirPath = filepath.Join(cwd, dirPath)
			}
			joined, err := ops.JoinProject(runner, ops.JoinProjectOptions{
				URL: *action.Arg, Dir: dirPath, From: action.Mod("from"), Version: version.Version, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			data := projectJoinData{Root: joined.Root, Destination: joined.Root, Loom: joined.Loom}
			var warnings []jsonWarning
			for _, repo := range joined.Repos {
				item := repoFetchData{Name: repo.Name, Path: repo.Path, Cloned: repo.Cloned}
				if repo.Err != nil {
					item.Error = toJSONError(lang, repo.Err).Message
					warnings = append(warnings, jsonWarning{Code: "E_REPO_FETCH_FAILED", Message: item.Error})
				}
				data.Repos = append(data.Repos, item)
			}
			return write(true, data, nil, warnings)
		}
		return fail(failure.New(failure.CodeCLINotImplemented, "error.cli.not_implemented",
			map[string]string{"subject": inv.Subject, "action": ":" + action.Name}))
	case "repo":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "list":
			repos, err := ops.ListRepos(ops.RepoOptions{Root: root, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			var data []repoData
			for _, repo := range repos {
				data = append(data, repoData{Name: repo.Name, URL: repo.URL, Branch: repo.Branch, Clone: repo.Clone})
			}
			return write(true, data, nil, nil)
		case "add":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.AddRepo(runner, ops.AddRepoOptions{Root: root, Name: action.Mod("name"), URL: *action.Arg, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, repoData{Name: result.Name, Path: result.Path, Branch: result.Branch, Adopted: result.Adopted}, nil,
				opsWarnings(lang, result.Warnings))
		case "fetch":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			results, err := ops.FetchRepos(runner, ops.RepoOptions{Root: root, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			var data []repoFetchData
			var warnings []jsonWarning
			failed := false
			for _, repo := range results {
				item := repoFetchData{Name: repo.Name, Path: repo.Path, Cloned: repo.Cloned}
				if repo.Err != nil {
					item.Error = toJSONError(lang, repo.Err).Message
					warnings = append(warnings, jsonWarning{Code: "E_REPO_FETCH_FAILED", Message: item.Error})
					failed = true
				}
				data = append(data, item)
			}
			code := write(true, data, nil, warnings)
			if failed {
				return 1
			}
			return code
		case "remove":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.RemoveRepo(runner, ops.RepoOptions{Root: root, Name: *action.Arg, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, repoData{Name: result.Name, Path: result.Path, Kept: result.CloneKept, Removed: result.PointerRemoved}, nil,
				opsWarnings(lang, result.Warnings))
		case "relocate":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			name := action.Mod("name")
			if name == "" {
				return fail(failure.New(failure.CodeCLIMissingValue, "error.cli.missing_value",
					map[string]string{"flag": "--name"}))
			}
			result, err := ops.RelocateRepo(runner, ops.RepoRelocateOptions{
				Root: root, Name: name, URL: *action.Arg, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, repoRelocateData{Name: result.Name, OldURL: result.OldURL, NewURL: result.NewURL,
				Clone: result.Clone, Changed: result.Changed}, nil, nil)
		case "check":
			result, err := ops.CheckRepos(runner, ops.RepoCheckOptions{Root: root, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			data := repoCheckData{OK: result.OK}
			for _, repo := range result.Repos {
				data.Repos = append(data.Repos, repoCheckStatusData{Name: repo.Name, Branch: repo.Branch, State: repo.State, Loom: repo.Loom})
			}
			code := write(true, data, nil, nil)
			if !result.OK {
				return 1
			}
			return code
		}
	case "agent":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "list":
			agents, err := ops.ListAgents(root)
			if err != nil {
				return fail(err)
			}
			var data []agentData
			for _, agent := range agents {
				data = append(data, agentData{Name: agent.Name, Declared: agent.Declared, Active: agent.Active, Mode: agent.Mode, Repos: splitRepos(agent.Repos)})
			}
			return write(true, data, nil, nil)
		case "add":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			_, reposSet := action.Modifiers["repos"]
			result, err := ops.AddAgent(runner, ops.AgentAddOptions{
				Root: root, Name: *action.Arg, Mode: action.Mod("mode"), Repos: action.Mod("repos"), ReposSet: reposSet,
				Missing: action.Mod("missing"), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, agentData{Name: result.Name, Mode: result.Mode, Repos: result.Repos, Active: true},
				nil, materializeWarnings(lang, result.Warnings))
		case "remove":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.RemoveAgent(runner, root, *action.Arg)
			if err != nil {
				return fail(err)
			}
			return write(true, agentData{Name: result.Name, Active: false}, nil, materializeWarnings(lang, result.Warnings))
		}
	case "skill":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "list":
			skills, err := ops.ListSkills(root, policy)
			if err != nil {
				return fail(err)
			}
			var data []skillData
			for _, skill := range skills {
				data = append(data, skillData{ID: skill.ID, Source: skill.Source, Ref: skill.Ref, Selected: skill.Selected, Agents: skill.Agents})
			}
			return write(true, data, nil, nil)
		case "add":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.AddSkill(runner, ops.SkillAddOptions{
				Root: root, Origin: *action.Arg, From: action.Mod("from"), Path: action.Mod("path"),
				Ref: action.Mod("ref"), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, linkData{Agents: result.Agents, Entries: result.Entries}, nil, materializeWarnings(lang, result.Warnings))
		case "update":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.UpdateSkill(runner, ops.SkillUpdateOptions{
				Root: root, ID: *action.Arg, Ref: action.Mod("ref"), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, skillUpdateData{
				ID: result.ID, Source: result.Source, OldCommit: result.OldCommit, NewCommit: result.NewCommit,
				Ref: result.Ref, Changed: result.Changed, Pinned: result.Pinned, UpToDate: result.UpToDate,
				Agents: result.Agents, Entries: result.Entries,
			}, nil, materializeWarnings(lang, result.Warnings))
		case "remove":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.RemoveSkill(runner, root, *action.Arg, policy)
			if err != nil {
				return fail(err)
			}
			return write(true, map[string]string{"skill": result.ID}, nil, materializeWarnings(lang, result.Warnings))
		}
	case "loom":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "push":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.PushLoom(runner, ops.LoomPushOptions{Root: root, Message: action.Mod("message")})
			if err != nil {
				return fail(err)
			}
			return write(true, loomPushData{Changes: result.Changes, Subject: result.Subject, Branch: result.Branch, Remote: result.Remote,
				Committed: result.Committed, Pushed: result.Pushed, UpToDate: result.UpToDate}, nil, nil)
		case "pull":
			result, err := ops.PullLoom(runner, ops.LoomPullOptions{Root: root, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, loomPullData{Branch: result.Branch, Updated: result.Updated, UpToDate: result.UpToDate,
				Agents: result.Agents, Entries: result.Entries, NewRepos: result.NewRepos, RemovedRepos: result.RemovedRepos},
				nil, materializeWarnings(lang, result.Warnings))
		case "relocate":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.RelocateLoom(runner, ops.LoomRelocateOptions{
				Root: root, URL: *action.Arg, From: action.Mod("from"),
				DryRun: action.Mod("dry-run") == "true", URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, loomRelocateData{URL: result.URL, From: result.From, Repos: result.Repos, Missing: result.Missing,
				Changed: result.Changed, DryRun: result.DryRun}, nil, opsWarnings(lang, result.Warnings))
		}
	case "knowledge":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "imports":
			entries, err := ops.ListImports(root, action.Mod("all") == "true")
			if err != nil {
				return fail(err)
			}
			var data []importLedgerEntryData
			for _, entry := range entries {
				data = append(data, importLedgerEntryData{
					Path: entry.Path, Kind: entry.Kind, Source: entry.Source,
					ImportedAt: entry.ImportedAt, Status: entry.Status, File: entry.File,
				})
			}
			return write(true, data, nil, nil)
		case "settle":
			all := action.Mod("all") == "true"
			path := ""
			if action.Arg != nil {
				path = *action.Arg
			}
			if path == "" && !all {
				return fail(failure.New(failure.CodeCLIMissingArg, "error.cli.missing_arg",
					map[string]string{"subject": "knowledge", "action": ":settle"}))
			}
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			settledPath, count, err := ops.SettleImport(root, path, all)
			if err != nil {
				return fail(err)
			}
			return write(true, settleData{Path: settledPath, All: all, Settled: count}, nil, nil)
		case "import":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.ApplyImport(runner, ops.ImportOptions{
				Root: root, Source: *action.Arg, From: action.Mod("from"), As: action.Mod("as"),
				Clean: action.Mod("clean"), DryRun: action.Mod("dry-run") == "true", URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			data := importData{Source: result.Plan.SourceName, Copied: result.Copied, Identical: result.Identical,
				Conflicts: result.Conflicts, Excluded: result.Excluded, Skills: result.SkillsAdded,
				MCP: result.MCP, MCPVars: result.MCPVars,
				Cleanup: result.Cleanup, Committed: result.CleanupCommit, PushReason: result.PushWarning,
				DryRun: action.Mod("dry-run") == "true"}
			for _, entry := range result.Plan.Entries {
				data.Plan = append(data.Plan, importEntryData{Source: entry.Source, Target: entry.Target, Action: entry.Action})
			}
			return write(true, data, nil, materializeWarnings(lang, result.Warnings))
		}
	case "mcp":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "list":
			statuses, warnings, err := ops.ListMCP(root, policy)
			if err != nil {
				return fail(err)
			}
			var data []mcpData
			for _, status := range statuses {
				data = append(data, mcpData{
					Name: status.Name, Type: status.Type, OS: status.OS, Repos: status.Repos, Target: status.Target,
					References: status.References, Trusted: status.Trusted, Disabled: status.Disabled,
					Agents: status.Agents,
				})
			}
			return write(true, data, nil, materializeWarnings(lang, warnings))
		case "disable", "enable":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			enable := action.Name == "enable"
			result, err := ops.SetMCPEnabled(runner, ops.MCPStateOptions{
				Root: root, Name: *action.Arg, Enable: enable, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, mcpToggleData{Name: result.Name, Disabled: result.Disabled, Enabled: !result.Disabled,
				Agents: result.Agents, Entries: result.Entries}, nil, materializeWarnings(lang, result.Warnings))
		}
	case "config":
		if action.Name != "lang" {
			break
		}
		value := ""
		if action.Arg != nil {
			value = *action.Arg
		}
		if value == "" {
			return write(true, configLangData{Lang: lang, Origin: string(origin)}, nil, nil)
		}
		if !i18n.Supported(value) {
			return fail(failure.New(failure.CodeConfigInvalidLang, "error.config.invalid_lang", map[string]string{"lang": value}))
		}
		if loadErr != nil {
			if failure.Is(loadErr, failure.CodeFormatNewer) {
				return fail(loadErr)
			}
			return fail(failure.New(failure.CodeConfigUnreadable, "error.config.unreadable", map[string]string{"file": configPath}))
		}
		if cfg.Format == 0 {
			cfg.Format = config.SupportedFormat
		}
		cfg.Lang = value
		if err := config.Save(dir, cfg); err != nil {
			return fail(err)
		}
		return write(true, configLangData{Lang: value, Saved: true}, nil, nil)
	}

	return fail(failure.New(failure.CodeCLINotImplemented, "error.cli.not_implemented",
		map[string]string{"subject": inv.Subject, "action": ":" + action.Name}))
}

func jsonCommand(inv grammar.Invocation) string {
	if inv.Global.Version {
		return "--version"
	}
	if inv.Subject == "" {
		return ""
	}
	if len(inv.Actions) == 0 {
		return inv.Subject
	}
	return inv.Subject + " :" + inv.Actions[0].Name
}

func splitRepos(value string) []string {
	if value == "" || value == "all" {
		return nil
	}
	return strings.Split(value, ",")
}

func toJSONError(lang string, err error) *jsonError {
	var ferr *failure.Error
	if errors.As(err, &ferr) {
		return &jsonError{Code: ferr.Code, Params: ferr.Params, Message: i18n.T(lang, ferr.Key, ferr.Params)}
	}
	return &jsonError{Code: failure.CodeGitFailed, Message: err.Error()}
}

func materializeWarnings(lang string, warnings []materialize.Warning) []jsonWarning {
	var out []jsonWarning
	for _, warning := range warnings {
		out = append(out, jsonWarning{Code: warning.Code, Params: warning.Params, Message: warningMessage(lang, warning)})
	}
	return out
}

func opsWarnings(lang string, warnings []ops.Warning) []jsonWarning {
	var out []jsonWarning
	for _, warning := range warnings {
		params := map[string]string{}
		for key, value := range warning.Params {
			params[key] = value
		}
		if warning.Reason != "" {
			params["reason"] = warning.Reason
		}
		out = append(out, jsonWarning{Code: warning.Code, Params: params, Message: warningMessage(lang, materialize.Warning{Code: warning.Code, Params: params})})
	}
	return out
}

func pushWarningsJSON(lang string, warnings []ops.Warning) []jsonWarning {
	return opsWarnings(lang, warnings)
}

func pendingWarnings(lang, root string) []jsonWarning {
	files, err := migrate.Default().PendingProject(root)
	if err != nil {
		return nil
	}
	var out []jsonWarning
	for _, file := range files {
		if file.Status == migrate.NeedsMigration {
			out = append(out, jsonWarning{Code: "W_MIGRATE_PENDING", Params: map[string]string{"path": file.Path},
				Message: i18n.T(lang, "cli.project.status.migration_pending", map[string]string{
					"path": file.Path, "kind": file.Kind, "found": strconv.Itoa(file.Found), "supported": strconv.Itoa(file.Supported),
				})})
		}
	}
	return out
}

// warningMessage translates a warning code, mirroring the text output.
func warningMessage(lang string, warning materialize.Warning) string {
	params := warning.Params
	switch warning.Code {
	case materialize.WTargetTracked:
		return i18n.T(lang, "warn.target.tracked", params)
	case materialize.WTargetExists:
		return i18n.T(lang, "warn.target.exists", params)
	case materialize.WLocalEdit:
		return i18n.T(lang, "warn.local_edit", params)
	case materialize.WStrategyFallback:
		return i18n.T(lang, "warn.strategy.fallback", params)
	case materialize.WCanonicalInvalid:
		return i18n.T(lang, "warn.canonical.invalid", params)
	case materialize.WAdapterKeyIgnored:
		return i18n.T(lang, "warn.adapter.key_ignored", params)
	case materialize.WAdapterInvalid:
		return i18n.T(lang, "warn.adapter.invalid", params)
	case materialize.WSkillScripts:
		return i18n.T(lang, "warn.skill.scripts", params)
	case materialize.WSkillLocalSource:
		return i18n.T(lang, "warn.skill.local_source", params)
	case materialize.WSkillLinkSkipped:
		return i18n.T(lang, "warn.skill.link_skipped", params)
	case ops.WImportConflict:
		return i18n.T(lang, "warn.import.conflict", params)
	case ops.WImportLinkSkipped:
		return i18n.T(lang, "warn.import.link_skipped", params)
	case ops.WImportTooLarge:
		return i18n.T(lang, "warn.import.too_large", params)
	case ops.WImportSecretSkipped:
		return i18n.T(lang, "warn.import.secret_skipped", params)
	case ops.WImportSkillInvalid:
		return i18n.T(lang, "warn.import.skill_invalid", params)
	case ops.WImportJSONCInvalid:
		return i18n.T(lang, "warn.import.jsonc_invalid", params)
	case ops.WImportLegacyAdapter:
		return i18n.T(lang, "warn.import.legacy_adapter", params)
	case ops.WImportCleanupSkipped:
		return i18n.T(lang, "warn.import.cleanup_skipped", nil)
	case ops.WImportNothing:
		return i18n.T(lang, "warn.import.nothing", nil)
	case ops.WMCPInvalid:
		return i18n.T(lang, "warn.mcp.invalid", params)
	case ops.WMCPUntrusted:
		return i18n.T(lang, "warn.mcp.untrusted", params)
	case ops.WMCPUnknownRepo:
		return i18n.T(lang, "warn.mcp.unknown_repo", params)
	case ops.WMCPRepoReferenced:
		return i18n.T(lang, "warn.mcp.repo_referenced", params)
	case ops.WMCPVarMissing:
		return i18n.T(lang, "warn.mcp.var_missing", params)
	case ops.WMCPVarChars:
		return i18n.T(lang, "warn.mcp.var_chars", params)
	case ops.WMCPExeMissing:
		return i18n.T(lang, "warn.mcp.exe_missing", params)
	case "W_PUSH_SKIPPED":
		reason := params["reason"]
		switch reason {
		case "no-upstream":
			reason = i18n.T(lang, "warn.push.reason.no_upstream", nil)
		case "foreign-commits":
			reason = i18n.T(lang, "warn.push.reason.foreign_commits", nil)
		}
		return i18n.T(lang, "warn.push_skipped", map[string]string{"reason": reason})
	case "W_PUBLIC_REPO_PRIVATE_LOOM":
		return i18n.T(lang, "warn.public_repo_private_loom", nil)
	}
	return warning.Code
}
