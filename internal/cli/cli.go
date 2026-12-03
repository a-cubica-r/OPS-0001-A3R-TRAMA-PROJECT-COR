// Package cli implements the command-line dispatch. It is the only package
// that writes to the output and fixes the process exit code.
package cli

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/project"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

// Run executes the command line in args and returns the process exit code.
//
// env is the environment reader (os.Getenv in production); it is injected so
// that tests never mutate the process environment. Normal output goes to
// stdout; errors always go to stderr, translated with i18n.
//
// A configuration that cannot be read never aborts the command: it is ignored
// with one warning, Default is used for the language, and the command keeps its
// own exit code. Writing with config :lang refuses to overwrite it.
func Run(args []string, env func(string) string, stdout, stderr io.Writer) int {
	return runWithPolicy(args, env, stdout, stderr, urlnorm.Policy{})
}

// runWithPolicy is Run with an explicit URL policy. Tests use it to allow
// local file remotes; production calls Run, which rejects them.
func runWithPolicy(args []string, env func(string) string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	inv, parseErr := grammar.Parse(args)
	flagLang := inv.Global.Lang
	envLang := env("TRAMA_LANG")

	dir, dirErr := config.Dir(runtime.GOOS, env)
	cfg := config.Default()
	var loadErr error
	configPath := ""
	if dirErr == nil {
		configPath = config.Path(dir)
		loaded, err := config.Load(dir)
		if err != nil {
			loadErr = err
		} else {
			cfg = loaded
		}
	}

	lang, origin := config.ResolveLang(flagLang, envLang, cfg.Lang)
	if inv.Global.JSON {
		if inv.Global.Help {
			return writeJSONEnvelope(stdout, false, "", nil,
				failure.New(failure.CodeCLIFlagConflict, "error.cli.json_help_conflict", nil), lang, nil)
		}
		if parseErr != nil {
			return writeJSONEnvelope(stdout, false, "", nil, parseErr, lang, nil)
		}
		return runJSON(inv, lang, dir, dirErr, loadErr, configPath, cfg, origin, stdout, policy)
	}
	p := newPrinter(inv, env, stdout, stderr)
	if loadErr != nil {
		warnConfigIgnored(p, lang, configPath, loadErr)
	}

	switch {
	case inv.Global.Help:
		writeHelp(p, lang, inv)
		return 0
	case inv.Global.Version:
		writeVersion(p, lang)
		return 0
	case parseErr != nil:
		return fail(p, lang, parseErr)
	case inv.Subject == "" || len(inv.Actions) == 0:
		writeHelp(p, lang, inv)
		return 0
	}

	if inv.Subject == "config" && inv.Actions[0].Name == "lang" {
		return runConfigLang(inv.Actions[0], dir, dirErr, loadErr, configPath, cfg, lang, origin, p)
	}
	if inv.Subject == "project" && inv.Actions[0].Name == "new" {
		return runProjectNew(inv.Actions[0], lang, p, policy)
	}
	if inv.Subject == "project" && inv.Actions[0].Name == "join" {
		return runProjectJoin(inv.Actions[0], lang, p, policy)
	}
	if inv.Subject == "project" {
		switch inv.Actions[0].Name {
		case "link":
			return runProjectLink(inv.Actions[0], lang, p, policy)
		case "unlink":
			return runProjectUnlink(lang, p)
		case "status":
			return runProjectStatus(lang, p, policy, configPath)
		case "doctor":
			return runProjectDoctor(lang, p, policy, configPath)
		case "migrate":
			return runProjectMigrate(inv.Actions[0], lang, p, policy)
		case "builtins":
			return runProjectBuiltins(inv.Actions[0], lang, p, policy)
		}
	}
	if inv.Subject == "loom" {
		switch inv.Actions[0].Name {
		case "push":
			return runLoomPush(inv.Actions[0], lang, p)
		case "pull":
			return runLoomPull(lang, p, policy)
		case "relocate":
			return runLoomRelocate(inv.Actions[0], lang, p, policy)
		}
	}
	if inv.Subject == "repo" {
		switch inv.Actions[0].Name {
		case "add":
			return runRepoAdd(inv.Actions[0], lang, p, policy)
		case "fetch":
			return runRepoFetch(lang, p, policy)
		case "list":
			return runRepoList(lang, p, policy)
		case "remove":
			return runRepoRemove(inv.Actions[0], lang, p, policy)
		case "check":
			return runRepoCheck(lang, p, policy)
		case "relocate":
			return runRepoRelocate(inv.Actions[0], lang, p, policy)
		}
	}
	if inv.Subject == "agent" {
		switch inv.Actions[0].Name {
		case "add":
			return runAgentAdd(inv.Actions[0], lang, p, policy)
		case "remove":
			return runAgentRemove(inv.Actions[0], lang, p)
		case "list":
			return runAgentList(lang, p)
		}
	}
	if inv.Subject == "knowledge" {
		switch inv.Actions[0].Name {
		case "import":
			return runKnowledgeImport(inv.Actions[0], lang, p, policy)
		case "imports":
			return runKnowledgeImports(inv.Actions[0], lang, p)
		case "settle":
			return runKnowledgeSettle(inv.Actions[0], lang, p)
		}
	}
	if inv.Subject == "mcp" {
		switch inv.Actions[0].Name {
		case "list":
			return runMCPList(lang, p, policy)
		case "disable":
			return runMCPToggle(inv.Actions[0], false, lang, p, policy)
		case "enable":
			return runMCPToggle(inv.Actions[0], true, lang, p, policy)
		}
	}
	if inv.Subject == "skill" {
		switch inv.Actions[0].Name {
		case "add":
			return runSkillAdd(inv.Actions[0], lang, p, policy)
		case "update":
			return runSkillUpdate(inv.Actions[0], lang, p, policy)
		case "list":
			return runSkillList(lang, p, policy)
		case "remove":
			return runSkillRemove(inv.Actions[0], lang, p, policy)
		}
	}

	action := inv.Actions[0]
	return fail(p, lang, failure.New(failure.CodeCLINotImplemented, "error.cli.not_implemented",
		map[string]string{"subject": inv.Subject, "action": ":" + action.Name}))
}

// newPrinter decides per-stream color and returns the output layer.
func newPrinter(inv grammar.Invocation, env func(string) string, stdout, stderr io.Writer) *ui.Printer {
	off := inv.Global.Offcolor || env("NO_COLOR") != ""
	colorOut := !off && ui.ColorCapable(stdout)
	colorErr := !off && ui.ColorCapable(stderr)
	p := ui.New(stdout, stderr, colorOut, colorErr)
	p.Progress = colorErr
	return p
}

// runProjectNew creates a project and its loom in the current directory.
func runProjectNew(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}
	remote := action.Mod("loom-remote")

	cwd, err := os.Getwd()
	if err != nil {
		return fail(p, lang, err)
	}

	runner, err := gitx.New(os.Environ)
	if err != nil {
		return fail(p, lang, err)
	}

	result, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       name,
		Dir:        cwd,
		LoomRemote: remote,
		Version:    version.Version,
		URLPolicy:  policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}

	p.Info(i18n.T(lang, "cli.project.new.done", map[string]string{"path": result.Root}))
	if result.RemoteConfigured {
		p.Info(i18n.T(lang, "cli.project.new.remote", map[string]string{"url": remote}))
	}
	return 0
}

// runProjectLink re-materializes every active agent.
func runProjectLink(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	interactive := stdinIsTerminal()
	result, err := ops.LinkProject(runner, ops.ProjectLinkOptions{
		Root:        root,
		Missing:     action.Mod("missing"),
		Interactive: interactive,
		Confirm:     confirmMissing(lang, p),
		MCP:         mcpOptions(lang, p, interactive),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}
	if result.Agents == 0 {
		p.Info(i18n.T(lang, "cli.project.link.none", nil))
		return 0
	}
	p.Info(i18n.T(lang, "cli.project.link.done", map[string]string{
		"agents":  strconv.Itoa(result.Agents),
		"entries": strconv.Itoa(result.Entries),
	}))
	writeMaterializeWarnings(p, lang, result.Warnings)
	return 0
}

// runProjectUnlink removes every materialization and keeps the agents active.
func runProjectUnlink(lang string, p *ui.Printer) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	result, err := ops.UnlinkProject(runner, root)
	if err != nil {
		return fail(p, lang, err)
	}
	if result.Agents == 0 {
		p.Info(i18n.T(lang, "cli.project.unlink.none", nil))
		return 0
	}
	p.Info(i18n.T(lang, "cli.project.unlink.done", map[string]string{
		"agents": strconv.Itoa(result.Agents),
	}))
	writeMaterializeWarnings(p, lang, result.Warnings)
	return 0
}

// runProjectStatus prints the offline status of the loom, repos and agents.
func runProjectStatus(lang string, p *ui.Printer, policy urlnorm.Policy, configPath string) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	status, err := ops.StatusProject(runner, root, policy)
	if err != nil {
		return fail(p, lang, err)
	}

	branch := status.Branch
	if branch == "" {
		branch = i18n.T(lang, "cli.value.none", nil)
	}
	loomState := i18n.T(lang, "cli.project.status.clean", nil)
	if status.Dirty {
		loomState = i18n.T(lang, "cli.project.status.dirty", nil)
	}
	p.Info(i18n.T(lang, "cli.project.status.loom", map[string]string{
		"branch": branch,
		"state":  loomState,
	}))

	if len(status.Repos) > 0 {
		rows := [][]string{{
			i18n.T(lang, "cli.project.status.repo_name", nil),
			i18n.T(lang, "cli.project.status.repo_state", nil),
		}}
		for _, repo := range status.Repos {
			state := i18n.T(lang, "cli.project.status.missing", nil)
			if repo.Present {
				state = i18n.T(lang, "cli.project.status.present", nil)
			}
			rows = append(rows, []string{repo.Name, state})
		}
		p.Table(rows)
	}

	if len(status.Agents) == 0 {
		p.Info(i18n.T(lang, "cli.project.status.no_agents", nil))
		return reportPending(p, lang, root)
	}
	rows := [][]string{{
		i18n.T(lang, "cli.project.status.agent_name", nil),
		i18n.T(lang, "cli.project.status.ok", nil),
		i18n.T(lang, "cli.project.status.missing_count", nil),
		i18n.T(lang, "cli.project.status.edited", nil),
		i18n.T(lang, "cli.project.status.broken", nil),
	}}
	for _, agent := range status.Agents {
		rows = append(rows, []string{
			agent.Name,
			strconv.Itoa(agent.OK),
			strconv.Itoa(agent.Missing),
			strconv.Itoa(agent.Edited),
			strconv.Itoa(agent.Broken),
		})
	}
	p.Table(rows)
	return reportPending(p, lang, root)
}

// reportPending informs read-only commands about pending migrations. A newer
// file is still E_FORMAT_NEWER; pending files never change the exit code.
func reportPending(p *ui.Printer, lang, root string) int {
	files, err := migrate.Default().PendingProject(root)
	if err != nil {
		return fail(p, lang, err)
	}
	for _, file := range files {
		switch file.Status {
		case migrate.Newer:
			return fail(p, lang, failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
				"file":      file.Path,
				"found":     strconv.Itoa(file.Found),
				"supported": strconv.Itoa(file.Supported),
			}))
		case migrate.NeedsMigration:
			p.Warn(i18n.T(lang, "cli.project.status.migration_pending", map[string]string{
				"path":      file.Path,
				"kind":      file.Kind,
				"found":     strconv.Itoa(file.Found),
				"supported": strconv.Itoa(file.Supported),
			}))
		}
	}
	return 0
}
func runProjectDoctor(lang string, p *ui.Printer, policy urlnorm.Policy, configPath string) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	report, err := ops.Doctor(runner, ops.DoctorOptions{
		Root:       root,
		ConfigPath: configPath,
		URLPolicy:  policy,
		Probe:      doctorProbe,
		EnvValue:   os.LookupEnv,
		GOOS:       runtime.GOOS,
	})
	if err != nil {
		return fail(p, lang, err)
	}

	yes, no := i18n.T(lang, "cli.yes", nil), i18n.T(lang, "cli.no", nil)
	dirLink, fileLink := no, no
	if report.LinkDir {
		dirLink = yes
	}
	if report.LinkFile {
		fileLink = yes
	}
	p.Info(i18n.T(lang, "cli.project.doctor.links", map[string]string{
		"dir":  dirLink,
		"file": fileLink,
	}))

	if len(report.Versions) > 0 {
		rows := [][]string{{
			i18n.T(lang, "cli.project.doctor.agents", nil),
			i18n.T(lang, "cli.project.doctor.version_header", nil),
			i18n.T(lang, "cli.project.doctor.status", nil),
		}}
		for _, version := range report.Versions {
			found := version.Found
			status := i18n.T(lang, "cli.version."+version.Status, nil)
			if found == "" {
				found = i18n.T(lang, "cli.value.none", nil)
				status = i18n.T(lang, "cli.version.unknown", nil)
			}
			rows = append(rows, []string{version.Name, found, status})
		}
		p.Table(rows)
	}

	if len(report.Builtins) > 0 {
		rows := [][]string{{
			i18n.T(lang, "cli.project.doctor.builtin", nil),
			i18n.T(lang, "cli.project.doctor.builtin_version", nil),
			i18n.T(lang, "cli.project.doctor.builtin_state", nil),
		}}
		for _, builtin := range report.Builtins {
			state := i18n.T(lang, "cli.project.doctor.builtin_active", nil)
			if builtin.Overridden {
				state = i18n.T(lang, "cli.project.doctor.builtin_overridden", nil)
			} else if builtin.Disabled {
				state = i18n.T(lang, "cli.project.doctor.builtin_disabled", nil)
			}
			rows = append(rows, []string{builtin.Name, builtin.Version, state})
		}
		p.Table(rows)
	}

	if len(report.Findings) == 0 {
		p.Info(i18n.T(lang, "cli.project.doctor.ok", nil))
		return 0
	}
	rows := [][]string{{
		i18n.T(lang, "cli.project.doctor.code", nil),
		i18n.T(lang, "cli.project.doctor.detail", nil),
	}}
	for _, finding := range report.Findings {
		rows = append(rows, []string{
			finding.Code,
			i18n.T(lang, doctorKey(finding.Code), finding.Params),
		})
	}
	p.Table(rows)
	return 0
}

func doctorKey(code string) string {
	switch code {
	case ops.DoctorRepoMissing:
		return "cli.project.doctor.repo_missing"
	case ops.DoctorPointerMissing:
		return "cli.project.doctor.pointer_missing"
	case ops.DoctorPointerForeign:
		return "cli.project.doctor.pointer_foreign"
	case ops.DoctorPointerInvalid:
		return "cli.project.doctor.pointer_invalid"
	case ops.DoctorTargetTracked:
		return "cli.project.doctor.target_tracked"
	case ops.DoctorTargetUnexpected:
		return "cli.project.doctor.target_unexpected"
	case ops.DoctorMigrationPending:
		return "cli.project.doctor.migration_pending"
	case ops.DoctorDuplicateSkills:
		return "cli.project.doctor.duplicate_skills"
	case ops.DoctorBuiltinOverridden:
		return "cli.project.doctor.builtin_overridden_finding"
	case ops.WMCPInvalid:
		return "cli.project.doctor.mcp_invalid"
	case ops.WMCPUnknownRepo:
		return "cli.project.doctor.mcp_unknown_repo"
	case ops.WMCPVarMissing:
		return "cli.project.doctor.mcp_var_missing"
	case ops.WMCPVarChars:
		return "cli.project.doctor.mcp_var_chars"
	case ops.WMCPExeMissing:
		return "cli.project.doctor.mcp_exe_missing"
	case ops.DoctorMCPRestart:
		return "cli.project.doctor.mcp_restart"
	default:
		return code
	}
}

// pendingWrite refuses a writing command when a project file needs migration.
func pendingWrite(root, lang string, p *ui.Printer) (int, bool) {
	if err := migrate.EnsureNoPending(root); err != nil {
		return fail(p, lang, err), true
	}
	return 0, false
}

// progress shows the progress indicator unless git may prompt or color is off.
func progress(p *ui.Printer, lang, key string, interactive bool) func() {
	if interactive || !p.Progress {
		return func() {}
	}
	p.StartProgress(i18n.T(lang, key, nil))
	return p.StopProgress
}

// runLoomPush commits the loom changes and pushes the current branch.
func runLoomPush(action grammar.Action, lang string, p *ui.Printer) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.push", interactive)
	result, err := ops.PushLoom(runner, ops.LoomPushOptions{
		Root:        root,
		Message:     action.Mod("message"),
		Interactive: interactive,
		OnChanges: func(changes []string) {
			if len(changes) > 0 {
				p.Info(i18n.T(lang, "cli.loom.push.changes", nil))
				for _, change := range changes {
					p.Detail(change)
				}
			}
		},
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}

	if result.Committed {
		p.OK(i18n.T(lang, "cli.loom.push.committed", map[string]string{
			"subject": result.Subject,
		}))
	}
	if result.Pushed {
		p.OK(i18n.T(lang, "cli.loom.push.pushed", map[string]string{
			"branch": result.Branch,
			"remote": result.Remote,
		}))
	}
	if result.UpToDate {
		p.OK(i18n.T(lang, "cli.loom.push.up_to_date", nil))
	}
	return 0
}

// runLoomPull fast-forwards the loom and re-materializes the active agents.
func runLoomPull(lang string, p *ui.Printer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.pull", interactive)
	result, err := ops.PullLoom(runner, ops.LoomPullOptions{
		Root:        root,
		Interactive: interactive,
		MCP:         mcpOptions(lang, p, interactive),
		URLPolicy:   policy,
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}

	if result.UpToDate {
		p.OK(i18n.T(lang, "cli.loom.pull.up_to_date", nil))
		return 0
	}
	p.OK(i18n.T(lang, "cli.loom.pull.done", map[string]string{"branch": result.Branch}))
	if result.Agents > 0 {
		p.Info(i18n.T(lang, "cli.loom.pull.relinked", map[string]string{
			"agents":  strconv.Itoa(result.Agents),
			"entries": strconv.Itoa(result.Entries),
		}))
	}
	if len(result.NewRepos) > 0 {
		p.Warn(i18n.T(lang, "cli.loom.pull.new_repos", map[string]string{
			"repos": strings.Join(result.NewRepos, ", "),
		}))
	}
	if len(result.RemovedRepos) > 0 {
		p.Warn(i18n.T(lang, "cli.loom.pull.removed_repos", map[string]string{
			"repos": strings.Join(result.RemovedRepos, ", "),
		}))
	}
	writeMaterializeWarnings(p, lang, result.Warnings)
	return 0
}

// runLoomRelocate changes the loom origin and rewrites the repo pointers.
func runLoomRelocate(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	url := ""
	if action.Arg != nil {
		url = *action.Arg
	}
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	dryRun := action.Mod("dry-run") == "true"
	result, err := ops.RelocateLoom(runner, ops.LoomRelocateOptions{
		Root:        root,
		URL:         url,
		From:        action.Mod("from"),
		DryRun:      dryRun,
		Interactive: stdinIsTerminal(),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}
	if dryRun {
		p.Info(i18n.T(lang, "cli.loom.relocate.plan", nil))
		for _, repo := range result.Repos {
			p.Detail(i18n.T(lang, "cli.loom.relocate.repo", map[string]string{"repo": repo}))
		}
	} else {
		p.OK(i18n.T(lang, "cli.loom.relocate.done", map[string]string{"url": result.URL}))
		for _, repo := range result.Repos {
			p.Info(i18n.T(lang, "cli.loom.relocate.repo_done", map[string]string{"repo": repo}))
		}
	}
	writeWarnings(p, lang, result.Warnings)
	p.Info(i18n.T(lang, "cli.loom.relocate.push", nil))
	return 0
}

// runRepoRelocate changes the manifest URL and the clone origin of one repo.
func runRepoRelocate(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	url := ""
	if action.Arg != nil {
		url = *action.Arg
	}
	name := action.Mod("name")
	if name == "" {
		return fail(p, lang, failure.New(failure.CodeCLIMissingValue, "error.cli.missing_value",
			map[string]string{"flag": "--name"}))
	}
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	result, err := ops.RelocateRepo(runner, ops.RepoRelocateOptions{
		Root: root, Name: name, URL: url, URLPolicy: policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}
	p.OK(i18n.T(lang, "cli.repo.relocate.done", map[string]string{
		"name": result.Name, "old": result.OldURL, "new": result.NewURL,
	}))
	if !result.Clone {
		p.Info(i18n.T(lang, "cli.repo.relocate.no_clone", nil))
	}
	p.Info(i18n.T(lang, "cli.loom.relocate.push", nil))
	return 0
}

// runProjectBuiltins lists the embedded commands or toggles one for this member.
func runProjectBuiltins(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	disable, hasDisable := action.Modifiers["disable"]
	enable, hasEnable := action.Modifiers["enable"]
	if hasDisable && hasEnable {
		return fail(p, lang, failure.New(failure.CodeCLIFlagConflict, "error.cli.flag_conflict", nil))
	}
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if hasDisable || hasEnable {
		if code, blocked := pendingWrite(root, lang, p); blocked {
			return code
		}
		name := disable
		if hasEnable {
			name = enable
		}
		status, linked, err := ops.SetBuiltinEnabled(runner, root, name, hasEnable, policy)
		if err != nil {
			return fail(p, lang, err)
		}
		key := "cli.project.builtins.disabled_done"
		if hasEnable {
			key = "cli.project.builtins.enabled_done"
		}
		p.OK(i18n.T(lang, key, map[string]string{"name": status.Name}))
		if linked.Agents > 0 {
			p.Info(i18n.T(lang, "cli.project.builtins.relinked", map[string]string{
				"agents": strconv.Itoa(linked.Agents), "entries": strconv.Itoa(linked.Entries),
			}))
		}
		writeMaterializeWarnings(p, lang, linked.Warnings)
		return 0
	}
	statuses, err := ops.ListBuiltins(root)
	if err != nil {
		return fail(p, lang, err)
	}
	if len(statuses) == 0 {
		p.Info(i18n.T(lang, "cli.project.builtins.empty", nil))
		return 0
	}
	yes, no := i18n.T(lang, "cli.yes", nil), i18n.T(lang, "cli.no", nil)
	rows := [][]string{{
		i18n.T(lang, "cli.project.builtins.name", nil),
		i18n.T(lang, "cli.project.builtins.version", nil),
		i18n.T(lang, "cli.project.builtins.disabled", nil),
		i18n.T(lang, "cli.project.builtins.overridden", nil),
	}}
	for _, status := range statuses {
		disabled, overridden := no, no
		if status.Disabled {
			disabled = yes
		}
		if status.Overridden {
			overridden = yes
		}
		rows = append(rows, []string{status.Name, status.Version, disabled, overridden})
	}
	p.Table(rows)
	return 0
}

// runRepoCheck reads each cloned repo's remote pointer and prints a table.
func runRepoCheck(lang string, p *ui.Printer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.check", interactive)
	result, err := ops.CheckRepos(runner, ops.RepoCheckOptions{
		Root:        root,
		Interactive: interactive,
		URLPolicy:   policy,
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}
	if len(result.Repos) == 0 {
		p.Info(i18n.T(lang, "cli.repo.check.none", nil))
		return 0
	}

	rows := [][]string{{
		i18n.T(lang, "cli.repo.check.repo", nil),
		i18n.T(lang, "cli.repo.check.state", nil),
	}}
	for _, repo := range result.Repos {
		rows = append(rows, []string{repo.Name, repoCheckState(lang, repo)})
	}
	p.Table(rows)
	if !result.OK {
		return 1
	}
	return 0
}

// repoCheckState translates one repo :check state.
func repoCheckState(lang string, status ops.RepoCheckStatus) string {
	switch status.State {
	case ops.CheckOK:
		return i18n.T(lang, "cli.repo.check.ok", nil)
	case ops.CheckMissing:
		return i18n.T(lang, "cli.repo.check.missing", nil)
	case ops.CheckForeign:
		return i18n.T(lang, "cli.repo.check.foreign", map[string]string{"loom": status.Loom})
	case ops.CheckInvalid:
		return i18n.T(lang, "cli.repo.check.invalid", nil)
	case ops.CheckUnreachable:
		return i18n.T(lang, "cli.repo.check.unreachable", nil)
	case ops.CheckNoClone:
		return i18n.T(lang, "cli.repo.check.no_clone", nil)
	default:
		return status.State
	}
}

// runProjectMigrate applies the pending format migrations with a backup.
func runProjectMigrate(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	dryRun := action.Mod("dry-run") == "true"
	result, err := ops.MigrateProject(runner, ops.MigrateOptions{
		Root:        root,
		DryRun:      dryRun,
		Interactive: stdinIsTerminal(),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}

	if result.UpToDate {
		p.OK(i18n.T(lang, "cli.project.migrate.up_to_date", nil))
		return 0
	}
	if dryRun {
		p.Info(i18n.T(lang, "cli.project.migrate.plan", nil))
		for _, file := range result.Files {
			p.Info(i18n.T(lang, "cli.project.migrate.file", map[string]string{
				"path": file.Path,
				"from": strconv.Itoa(file.From),
				"to":   strconv.Itoa(file.To),
			}))
		}
		if result.NetworkPending {
			p.Info(i18n.T(lang, "cli.project.migrate.network_pending", nil))
		}
		return 0
	}

	p.OK(i18n.T(lang, "cli.project.migrate.done", map[string]string{
		"count":  strconv.Itoa(result.Migrated),
		"backup": result.Backup,
	}))
	if result.Agents > 0 {
		p.Info(i18n.T(lang, "cli.project.migrate.relinked", map[string]string{
			"agents":  strconv.Itoa(result.Agents),
			"entries": strconv.Itoa(result.Entries),
		}))
	}
	writeWarnings(p, lang, result.PushWarnings)
	writeMaterializeWarnings(p, lang, result.Warnings)
	p.Info(i18n.T(lang, "cli.project.migrate.push", nil))
	return 0
}

// runKnowledgeImports lists the ledger entries pending normalization.
func runKnowledgeImports(action grammar.Action, lang string, p *ui.Printer) int {
	_, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	entries, err := ops.ListImports(root, action.Mod("all") == "true")
	if err != nil {
		return fail(p, lang, err)
	}
	if len(entries) == 0 {
		p.Info(i18n.T(lang, "cli.knowledge.imports.empty", nil))
		return 0
	}
	rows := [][]string{{
		i18n.T(lang, "cli.knowledge.imports.path", nil),
		i18n.T(lang, "cli.knowledge.imports.kind", nil),
		i18n.T(lang, "cli.knowledge.imports.source", nil),
		i18n.T(lang, "cli.knowledge.imports.imported", nil),
		i18n.T(lang, "cli.knowledge.imports.status", nil),
		i18n.T(lang, "cli.knowledge.imports.file", nil),
	}}
	for _, entry := range entries {
		rows = append(rows, []string{
			entry.Path,
			entry.Kind,
			entry.Source,
			entry.ImportedAt,
			i18n.T(lang, "cli.knowledge.imports.status."+entry.Status, nil),
			i18n.T(lang, "cli.knowledge.imports.file."+entry.File, nil),
		})
	}
	p.Table(rows)
	return 0
}

// runKnowledgeSettle marks one imported path, or every pending path, settled.
func runKnowledgeSettle(action grammar.Action, lang string, p *ui.Printer) int {
	all := action.Mod("all") == "true"
	path := ""
	if action.Arg != nil {
		path = *action.Arg
	}
	if path == "" && !all {
		return fail(p, lang, failure.New(failure.CodeCLIMissingArg, "error.cli.missing_arg",
			map[string]string{"subject": "knowledge", "action": ":settle"}))
	}
	_, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	settledPath, count, err := ops.SettleImport(root, path, all)
	if err != nil {
		return fail(p, lang, err)
	}
	if all {
		p.OK(i18n.T(lang, "cli.knowledge.settle.all", map[string]string{"count": strconv.Itoa(count)}))
	} else {
		p.OK(i18n.T(lang, "cli.knowledge.settle.done", map[string]string{"path": settledPath}))
	}
	p.Info(i18n.T(lang, "cli.knowledge.settle.push", nil))
	return 0
}

// runKnowledgeImport imports existing agent knowledge into the loom.
func runKnowledgeImport(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	source := ""
	if action.Arg != nil {
		source = *action.Arg
	}
	from, as, clean := action.Mod("from"), action.Mod("as"), action.Mod("clean")
	_, asSet := action.Modifiers["as"]
	_, cleanSet := action.Modifiers["clean"]
	if from == "repo" && asSet && as != "knowledge" {
		return fail(p, lang, failure.New(failure.CodeCLIFlagConflict, "error.cli.import_flag_conflict", nil))
	}
	if from == "path" && cleanSet {
		return fail(p, lang, failure.New(failure.CodeCLIFlagConflict, "error.cli.import_flag_conflict", nil))
	}

	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	interactive := stdinIsTerminal()
	opts := ops.ImportOptions{
		Root:        root,
		Source:      source,
		From:        from,
		As:          as,
		Clean:       clean,
		DryRun:      action.Mod("dry-run") == "true",
		Interactive: interactive,
		URLPolicy:   policy,
	}
	if interactive {
		opts.Confirm = confirmImportCleanup(lang, p)
	}
	result, err := ops.ApplyImport(runner, opts)
	if err != nil {
		return fail(p, lang, err)
	}

	if opts.DryRun {
		p.Info(i18n.T(lang, "cli.import.dry_run", nil))
		rows := [][]string{{
			i18n.T(lang, "cli.import.action", nil),
			i18n.T(lang, "cli.import.source", nil),
			i18n.T(lang, "cli.import.target", nil),
		}}
		for _, entry := range result.Plan.Entries {
			rows = append(rows, []string{
				i18n.T(lang, "cli.import.action."+entry.Action, nil),
				entry.Source,
				entry.Target,
			})
		}
		p.Table(rows)
		writeMCPImport(p, lang, result.MCP, result.MCPVars)
		writeMaterializeWarnings(p, lang, result.Warnings)
		return 0
	}

	p.OK(i18n.T(lang, "cli.import.done", map[string]string{
		"copied":    strconv.Itoa(result.Copied),
		"identical": strconv.Itoa(result.Identical),
		"conflicts": strconv.Itoa(result.Conflicts),
		"skills":    strconv.Itoa(result.SkillsAdded),
		"source":    result.Plan.SourceName,
	}))
	writeMCPImport(p, lang, result.MCP, result.MCPVars)
	if result.CleanupCommit {
		p.Info(i18n.T(lang, "cli.import.cleanup", map[string]string{
			"count": strconv.Itoa(len(result.Cleanup)),
			"repo":  result.Plan.SourceName,
		}))
	} else if from == "repo" {
		p.Info(i18n.T(lang, "cli.import.cleanup.none", map[string]string{
			"repo": result.Plan.SourceName,
		}))
	}
	writeWarnings(p, lang, pushWarnings(result.PushWarning))
	writeMaterializeWarnings(p, lang, result.Warnings)
	p.Info(i18n.T(lang, "cli.import.push", nil))
	return 0
}

// confirmImportCleanup asks once, on stderr, before removing tracked files.
func confirmImportCleanup(lang string, p *ui.Printer) func([]string) (bool, error) {
	return func(paths []string) (bool, error) {
		p.Prompt(i18n.T(lang, "cli.import.cleanup.list", nil))
		for _, path := range paths {
			p.Prompt(path)
		}
		p.Prompt(i18n.T(lang, "cli.import.cleanup.ask", nil))
		return readYes(stdinReader)
	}
}

func pushWarnings(reason string) []ops.Warning {
	if reason == "" {
		return nil
	}
	return []ops.Warning{{Code: guard.WarningPushSkipped, Reason: reason}}
}

// runSkillAdd copies a skill into the pool and re-materializes.
func runSkillAdd(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	origin := ""
	if action.Arg != nil {
		origin = *action.Arg
	}
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	from := action.Mod("from")
	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.clone", interactive)
	result, err := ops.AddSkill(runner, ops.SkillAddOptions{
		Root:        root,
		Origin:      origin,
		From:        from,
		Path:        action.Mod("path"),
		Ref:         action.Mod("ref"),
		Interactive: interactive,
		URLPolicy:   policy,
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}
	p.OK(i18n.T(lang, "cli.skill.add.done", map[string]string{"skill": result.ID}))
	writeMaterializeWarnings(p, lang, result.Warnings)
	p.Info(i18n.T(lang, "cli.skill.push", nil))
	return 0
}

// runSkillUpdate refreshes a skill from its recorded origin and re-materializes.
func runSkillUpdate(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	id := ""
	if action.Arg != nil {
		id = *action.Arg
	}
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.clone", interactive)
	result, err := ops.UpdateSkill(runner, ops.SkillUpdateOptions{
		Root:        root,
		ID:          id,
		Ref:         action.Mod("ref"),
		Interactive: interactive,
		URLPolicy:   policy,
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}
	switch {
	case result.Pinned:
		p.Info(i18n.T(lang, "cli.skill.update.pinned", map[string]string{
			"skill":  result.ID,
			"commit": result.NewCommit,
		}))
		return 0
	case result.UpToDate:
		p.OK(i18n.T(lang, "cli.skill.update.up_to_date", map[string]string{"skill": result.ID}))
		return 0
	}
	p.OK(i18n.T(lang, "cli.skill.update.done", map[string]string{
		"skill": result.ID, "old": result.OldCommit, "new": result.NewCommit,
	}))
	writeMaterializeWarnings(p, lang, result.Warnings)
	p.Info(i18n.T(lang, "cli.skill.push", nil))
	return 0
}

// runSkillList prints the pool and where each skill is selected.
func runSkillList(lang string, p *ui.Printer, policy urlnorm.Policy) int {
	cwd, err := os.Getwd()
	if err != nil {
		return fail(p, lang, err)
	}
	root, err := project.Locate(cwd)
	if err != nil {
		return fail(p, lang, err)
	}
	skills, err := ops.ListSkills(root, policy)
	if err != nil {
		return fail(p, lang, err)
	}
	if len(skills) == 0 {
		p.Info(i18n.T(lang, "cli.skill.list.empty", nil))
		return 0
	}
	yes, no := i18n.T(lang, "cli.yes", nil), i18n.T(lang, "cli.no", nil)
	rows := [][]string{{
		i18n.T(lang, "cli.skill.list.id", nil),
		i18n.T(lang, "cli.skill.list.source", nil),
		i18n.T(lang, "cli.skill.list.ref", nil),
		i18n.T(lang, "cli.skill.list.selected", nil),
		i18n.T(lang, "cli.skill.list.agents", nil),
	}}
	for _, skill := range skills {
		selected := no
		if skill.Selected {
			selected = yes
		}
		agents := strings.Join(skill.Agents, ", ")
		if agents == "" {
			agents = i18n.T(lang, "cli.value.none", nil)
		}
		rows = append(rows, []string{skill.ID, skill.Source, skill.Ref, selected, agents})
	}
	p.Table(rows)
	return 0
}

// runSkillRemove undoes a skill and removes it from the pool and selections.
func runSkillRemove(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	id := ""
	if action.Arg != nil {
		id = *action.Arg
	}
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	result, err := ops.RemoveSkill(runner, root, id, policy)
	if err != nil {
		return fail(p, lang, err)
	}
	p.OK(i18n.T(lang, "cli.skill.remove.done", map[string]string{"skill": result.ID}))
	writeMaterializeWarnings(p, lang, result.Warnings)
	p.Info(i18n.T(lang, "cli.skill.push", nil))
	return 0
}

// runRepoAdd clones a repository and records it in the loom manifest.
func runRepoAdd(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	url := ""
	if action.Arg != nil {
		url = *action.Arg
	}

	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}

	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.clone", interactive)
	result, err := ops.AddRepo(runner, ops.AddRepoOptions{
		Root:        root,
		Name:        action.Mod("name"),
		URL:         url,
		Interactive: interactive,
		URLPolicy:   policy,
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}

	p.Info(i18n.T(lang, "cli.repo.add.done", map[string]string{
		"name": result.Name,
		"path": result.Path,
	}))
	p.Info(i18n.T(lang, "cli.repo.manifest.local", nil))
	writeWarnings(p, lang, result.Warnings)
	return 0
}

// runRepoList prints every manifest entry and whether its clone exists.
func runRepoList(lang string, p *ui.Printer, policy urlnorm.Policy) int {
	cwd, err := os.Getwd()
	if err != nil {
		return fail(p, lang, err)
	}
	root, err := project.Locate(cwd)
	if err != nil {
		return fail(p, lang, err)
	}

	repos, err := ops.ListRepos(ops.RepoOptions{Root: root, URLPolicy: policy})
	if err != nil {
		return fail(p, lang, err)
	}
	if len(repos) == 0 {
		p.Info(i18n.T(lang, "cli.repo.list.empty", nil))
		return 0
	}

	rows := [][]string{{
		i18n.T(lang, "cli.repo.list.name", nil),
		i18n.T(lang, "cli.repo.list.url", nil),
		i18n.T(lang, "cli.repo.list.branch", nil),
		i18n.T(lang, "cli.repo.list.clone", nil),
	}}
	for _, repo := range repos {
		clone := i18n.T(lang, "cli.repo.list.clone.missing", nil)
		if repo.Clone {
			clone = i18n.T(lang, "cli.repo.list.clone.present", nil)
		}
		rows = append(rows, []string{repo.Name, repo.URL, repo.Branch, clone})
	}
	p.Table(rows)
	return 0
}

// runRepoRemove drops the pointer and the manifest entry, keeping the clone.
func runRepoRemove(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}

	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}

	result, err := ops.RemoveRepo(runner, ops.RepoOptions{
		Root:        root,
		Name:        name,
		Interactive: stdinIsTerminal(),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}

	p.Info(i18n.T(lang, "cli.repo.remove.done", map[string]string{"name": result.Name}))
	if result.CloneKept {
		p.Info(i18n.T(lang, "cli.repo.remove.clone_kept", map[string]string{"path": result.Path}))
	} else {
		p.Info(i18n.T(lang, "cli.repo.remove.no_clone", nil))
	}
	p.Info(i18n.T(lang, "cli.repo.manifest.local", nil))
	writeWarnings(p, lang, result.Warnings)
	return 0
}

// runProjectJoin clones a loom (or discovers it from a code repo) and builds
// the local project with every repository in the manifest.
func runProjectJoin(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	url := ""
	if action.Arg != nil {
		url = *action.Arg
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fail(p, lang, err)
	}
	dir := action.Mod("dir")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(cwd, dir)
	}

	runner, err := gitx.New(os.Environ)
	if err != nil {
		return fail(p, lang, err)
	}

	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.clone", interactive)
	result, err := ops.JoinProject(runner, ops.JoinProjectOptions{
		URL:         url,
		Dir:         dir,
		From:        action.Mod("from"),
		Interactive: interactive,
		Version:     version.Version,
		URLPolicy:   policy,
		OnDestination: func(path string) {
			p.Info(i18n.T(lang, "cli.project.join.destination", map[string]string{"path": path}))
		},
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}

	p.Info(i18n.T(lang, "cli.project.join.done", map[string]string{"path": result.Root}))
	return reportFetched(lang, result.Repos, p)
}

// runRepoFetch clones the manifest repositories whose folder is missing.
func runRepoFetch(lang string, p *ui.Printer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}

	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.fetch", interactive)
	results, err := ops.FetchRepos(runner, ops.RepoOptions{
		Root:        root,
		Interactive: interactive,
		URLPolicy:   policy,
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}
	if len(results) == 0 {
		p.Info(i18n.T(lang, "cli.repo.fetch.none", nil))
		return 0
	}
	return reportFetched(lang, results, p)
}

// reportFetched prints successful clones and each clone failure; any failure
// makes the command exit with 1.
func reportFetched(lang string, repos []ops.FetchResult, p *ui.Printer) int {
	failed := 0
	for _, repo := range repos {
		if repo.Err != nil {
			printFailure(p, lang, repo.Err)
			failed++
			continue
		}
		if repo.Cloned {
			p.Info(i18n.T(lang, "cli.repo.fetch.done", map[string]string{
				"name": repo.Name,
				"path": repo.Path,
			}))
		}
	}
	if failed > 0 {
		p.Error(i18n.T(lang, "cli.repo.fetch.failed", map[string]string{
			"count": strconv.Itoa(failed),
		}))
		return 1
	}
	return 0
}

// confirmMissing asks once, on stderr, whether to clone the missing repos.
func confirmMissing(lang string, p *ui.Printer) func([]string) (bool, error) {
	return func(missing []string) (bool, error) {
		p.Prompt(i18n.T(lang, "cli.repo.missing.list", map[string]string{
			"repos": strings.Join(missing, ", "),
		}))
		p.Prompt(i18n.T(lang, "cli.repo.missing.ask", nil))
		return readYes(stdinReader)
	}
}

// readYes reads one line and accepts y, yes, s or si; anything else is no.
func readYes(r io.Reader) (bool, error) {
	if r == nil {
		return false, nil
	}
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && len(line) == 0 {
		return false, nil
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "s", "si":
		return true, nil
	}
	return false, nil
}

// runAgentAdd activates a declared agent and materializes it.
func runAgentAdd(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}
	_, reposSet := action.Modifiers["repos"]

	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	interactive := stdinIsTerminal()
	stop := progress(p, lang, "cli.progress.fetch", interactive)
	result, err := ops.AddAgent(runner, ops.AgentAddOptions{
		Root:        root,
		Name:        name,
		Mode:        action.Mod("mode"),
		Repos:       action.Mod("repos"),
		ReposSet:    reposSet,
		Missing:     action.Mod("missing"),
		Interactive: interactive,
		Confirm:     confirmMissing(lang, p),
		MCP:         mcpOptions(lang, p, interactive),
		URLPolicy:   policy,
	})
	stop()
	if err != nil {
		return fail(p, lang, err)
	}

	p.Info(i18n.T(lang, "cli.agent.add.done", map[string]string{
		"agent": result.Name,
		"mode":  modeName(lang, result.Mode),
	}))
	if result.Mode == "repo" {
		if len(result.Repos) == 0 {
			p.Info(i18n.T(lang, "cli.agent.add.no_repos", nil))
		} else {
			p.Info(i18n.T(lang, "cli.agent.add.repos", map[string]string{
				"repos": strings.Join(result.Repos, ", "),
			}))
		}
	}
	if result.Name == "claude" {
		p.Info(i18n.T(lang, "cli.agent.add.claude_imports", nil))
	}
	writeMaterializeWarnings(p, lang, result.Warnings)
	return 0
}

// runAgentRemove deactivates an agent and undoes its materializations.
func runAgentRemove(action grammar.Action, lang string, p *ui.Printer) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}

	runner, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	if code, blocked := pendingWrite(root, lang, p); blocked {
		return code
	}
	result, err := ops.RemoveAgent(runner, root, name)
	if err != nil {
		return fail(p, lang, err)
	}

	p.Info(i18n.T(lang, "cli.agent.remove.done", map[string]string{"agent": result.Name}))
	writeMaterializeWarnings(p, lang, result.Warnings)
	return 0
}

// runAgentList prints declared and active agents.
func runAgentList(lang string, p *ui.Printer) int {
	cwd, err := os.Getwd()
	if err != nil {
		return fail(p, lang, err)
	}
	root, err := project.Locate(cwd)
	if err != nil {
		return fail(p, lang, err)
	}
	agents, err := ops.ListAgents(root)
	if err != nil {
		return fail(p, lang, err)
	}
	if len(agents) == 0 {
		p.Info(i18n.T(lang, "cli.agent.list.empty", nil))
		return 0
	}

	rows := [][]string{{
		i18n.T(lang, "cli.agent.list.agent", nil),
		i18n.T(lang, "cli.agent.list.state", nil),
		i18n.T(lang, "cli.agent.list.mode", nil),
		i18n.T(lang, "cli.agent.list.repos", nil),
	}}
	for _, agent := range agents {
		stateKey := "cli.agent.list.inactive"
		mode := i18n.T(lang, "cli.value.none", nil)
		repos := i18n.T(lang, "cli.value.none", nil)
		if agent.Active {
			stateKey = "cli.agent.list.active"
			mode = modeName(lang, agent.Mode)
			repos = agent.Repos
		}
		rows = append(rows, []string{
			agent.Name,
			i18n.T(lang, stateKey, nil),
			mode,
			repos,
		})
	}
	p.Table(rows)
	return 0
}

func modeName(lang, mode string) string {
	switch mode {
	case "repo":
		return i18n.T(lang, "cli.mode.repo", nil)
	case "project":
		return i18n.T(lang, "cli.mode.project", nil)
	default:
		return mode
	}
}

func strategyName(lang, strategy string) string {
	switch strategy {
	case "reference":
		return i18n.T(lang, "cli.strategy.reference", nil)
	case "link":
		return i18n.T(lang, "cli.strategy.link", nil)
	case "copy":
		return i18n.T(lang, "cli.strategy.copy", nil)
	default:
		return strategy
	}
}

// writeMaterializeWarnings prints the notices produced by materialization.
func writeMaterializeWarnings(p *ui.Printer, lang string, warnings []materialize.Warning) {
	for _, warning := range warnings {
		switch warning.Code {
		case materialize.WTargetTracked:
			p.Warn(i18n.T(lang, "warn.target.tracked", warning.Params))
		case materialize.WTargetExists:
			p.Warn(i18n.T(lang, "warn.target.exists", warning.Params))
		case materialize.WLocalEdit:
			p.Warn(i18n.T(lang, "warn.local_edit", warning.Params))
		case materialize.WStrategyFallback:
			params := map[string]string{
				"path": warning.Params["path"],
				"from": strategyName(lang, warning.Params["from"]),
				"to":   strategyName(lang, warning.Params["to"]),
			}
			p.Warn(i18n.T(lang, "warn.strategy.fallback", params))
		case materialize.WCanonicalInvalid:
			p.Warn(i18n.T(lang, "warn.canonical.invalid", warning.Params))
		case materialize.WAdapterKeyIgnored:
			p.Warn(i18n.T(lang, "warn.adapter.key_ignored", warning.Params))
		case materialize.WAdapterInvalid:
			p.Warn(i18n.T(lang, "warn.adapter.invalid", warning.Params))
		case materialize.WSkillScripts:
			p.Warn(i18n.T(lang, "warn.skill.scripts", warning.Params))
		case materialize.WSkillLocalSource:
			p.Warn(i18n.T(lang, "warn.skill.local_source", warning.Params))
		case materialize.WSkillLinkSkipped:
			p.Warn(i18n.T(lang, "warn.skill.link_skipped", warning.Params))
		case ops.WImportConflict:
			p.Warn(i18n.T(lang, "warn.import.conflict", warning.Params))
		case ops.WImportLinkSkipped:
			p.Warn(i18n.T(lang, "warn.import.link_skipped", warning.Params))
		case ops.WImportTooLarge:
			p.Warn(i18n.T(lang, "warn.import.too_large", warning.Params))
		case ops.WImportSecretSkipped:
			p.Warn(i18n.T(lang, "warn.import.secret_skipped", warning.Params))
		case ops.WImportSkillInvalid:
			p.Warn(i18n.T(lang, "warn.import.skill_invalid", warning.Params))
		case ops.WImportJSONCInvalid:
			p.Warn(i18n.T(lang, "warn.import.jsonc_invalid", warning.Params))
		case ops.WImportLegacyAdapter:
			p.Warn(i18n.T(lang, "warn.import.legacy_adapter", warning.Params))
		case ops.WImportCleanupSkipped:
			p.Warn(i18n.T(lang, "warn.import.cleanup_skipped", nil))
		case ops.WImportNothing:
			p.Warn(i18n.T(lang, "warn.import.nothing", nil))
		case ops.WMCPInvalid:
			p.Warn(i18n.T(lang, "warn.mcp.invalid", warning.Params))
		case ops.WMCPUntrusted:
			p.Warn(i18n.T(lang, "warn.mcp.untrusted", warning.Params))
		case ops.WMCPUnknownRepo:
			p.Warn(i18n.T(lang, "warn.mcp.unknown_repo", warning.Params))
		case ops.WMCPVarChars:
			p.Warn(i18n.T(lang, "warn.mcp.var_chars", warning.Params))
		}
	}
}

// openProject resolves the project root from the current directory and checks
// that git is available.
func openProject() (gitx.Runner, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	root, err := project.Locate(cwd)
	if err != nil {
		return nil, "", err
	}
	runner, err := gitx.New(os.Environ)
	if err != nil {
		return nil, "", err
	}
	return runner, root, nil
}

// stdinIsTerminal reports whether git may prompt on the terminal for
// credentials. It is a variable so tests can force the non-interactive path.
var stdinIsTerminal = terminalStdin

// stdinReader is the input used for interactive confirmations. Tests replace
// it; production reads the process stdin.
var stdinReader io.Reader = os.Stdin

// doctorProbe runs an agent version command. Tests replace it; nil uses the
// production probe.
var doctorProbe func(driver.Probe) (string, error)

func terminalStdin() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// writeWarnings prints non-blocking notices to stderr.
func writeWarnings(p *ui.Printer, lang string, warnings []ops.Warning) {
	for _, warning := range warnings {
		switch warning.Code {
		case guard.WarningPushSkipped:
			p.Warn(i18n.T(lang, "warn.push_skipped", map[string]string{
				"reason": pushReason(lang, warning.Reason),
			}))
		case ops.WarningPublicRepoPrivateLoom:
			p.Warn(i18n.T(lang, "warn.public_repo_private_loom", nil))
		case ops.WMCPRepoReferenced:
			p.Warn(i18n.T(lang, "warn.mcp.repo_referenced", warning.Params))
		case ops.WarningRelocateMissingClone:
			p.Warn(i18n.T(lang, "warn.relocate.missing_clone", warning.Params))
		}
	}
}

// pushReason translates the push lock reasons.
func pushReason(lang, reason string) string {
	switch reason {
	case guard.ReasonNoUpstream:
		return i18n.T(lang, "warn.push.reason.no_upstream", nil)
	case guard.ReasonForeignCommits:
		return i18n.T(lang, "warn.push.reason.foreign_commits", nil)
	default:
		return reason
	}
}

// runConfigLang shows the effective language or saves a new one.
func runConfigLang(action grammar.Action, dir string, dirErr, loadErr error, configPath string, cfg config.Config, lang string, origin config.Origin, p *ui.Printer) int {
	if action.Arg == nil {
		originText := i18n.T(lang, "cli.lang.origin."+string(origin), nil)
		p.Info(i18n.T(lang, "cli.lang.show", map[string]string{
			"lang":   lang,
			"origin": originText,
		}))
		return 0
	}

	value := *action.Arg
	if !i18n.Supported(value) {
		return fail(p, lang, failure.New(failure.CodeConfigInvalidLang, "error.config.invalid_lang",
			map[string]string{"lang": value}))
	}
	if dirErr != nil {
		return fail(p, lang, dirErr)
	}
	if loadErr != nil {
		if failure.Is(loadErr, failure.CodeFormatNewer) {
			return fail(p, lang, loadErr)
		}
		return fail(p, lang, failure.New(failure.CodeConfigUnreadable, "error.config.unreadable",
			map[string]string{"file": configPath}))
	}

	if cfg.Format == 0 {
		cfg.Format = config.SupportedFormat
	}
	cfg.Lang = value
	if err := config.Save(dir, cfg); err != nil {
		return fail(p, lang, err)
	}

	p.Info(i18n.T(value, "cli.lang.set", map[string]string{"lang": value}))
	return 0
}

// warnConfigIgnored writes one translated warning; the reason never repeats
// the path already shown by {file}.
func warnConfigIgnored(p *ui.Printer, lang, path string, err error) {
	p.Warn(i18n.T(lang, "cli.config.ignored", map[string]string{
		"file":   path,
		"reason": configReason(lang, err),
	}))
}

// configReason translates the failure into a short reason without the path.
func configReason(lang string, err error) string {
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		return i18n.T(lang, "cli.config.reason.other", nil)
	}

	switch ferr.Code {
	case failure.CodeFormatInvalid:
		return i18n.T(lang, "cli.config.reason.format_invalid", nil)
	case failure.CodeFormatNewer:
		return i18n.T(lang, "cli.config.reason.format_newer", map[string]string{
			"found":     ferr.Params["found"],
			"supported": ferr.Params["supported"],
		})
	case failure.CodeStoreRead, failure.CodeStoreNotFound, failure.CodeStoreWrite:
		return i18n.T(lang, "cli.config.reason.read", nil)
	default:
		return i18n.T(lang, "cli.config.reason.other", nil)
	}
}

// writeVersion prints the version in lang.
func writeVersion(p *ui.Printer, lang string) {
	p.Info(i18n.T(lang, "cli.version.full", map[string]string{
		"version": version.Version,
		"commit":  version.Commit,
		"date":    version.Date,
		"os":      runtime.GOOS,
		"arch":    runtime.GOARCH,
	}))
}

// fail prints a translated failure to stderr and returns its exit code.
func fail(p *ui.Printer, lang string, err error) int {
	printFailure(p, lang, err)

	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		return 1
	}
	return exitCode(ferr)
}

// printFailure writes one failure, translated when it carries a dictionary key.
func printFailure(p *ui.Printer, lang string, err error) {
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		p.Error(err.Error())
		return
	}

	p.Error(i18n.T(lang, ferr.Key, ferr.Params))
}

// exitCode maps a failure to the process exit code: usage errors return 2;
// any other error returns 1. E_CONFIG_INVALID_LANG, E_PROJECT_INVALID_NAME and
// E_REPO_INVALID_NAME are bad argument values and return 2; the rest of
// E_PROJECT_*, E_REPO_* and the format/store/migrate errors return 1.
func exitCode(err *failure.Error) int {
	switch err.Code {
	case failure.CodeCLIUnknownSubject,
		failure.CodeCLIUnknownAction,
		failure.CodeCLIUnknownFlag,
		failure.CodeCLIMissingAction,
		failure.CodeCLIMissingValue,
		failure.CodeCLIArgPosition,
		failure.CodeCLITooManyArgs,
		failure.CodeCLIMissingArg,
		failure.CodeCLIMultipleActions,
		failure.CodeCLIDuplicateFlag,
		failure.CodeCLIInvalidValue,
		failure.CodeCLIFlagConflict,
		failure.CodeConfigInvalidLang,
		failure.CodeProjectInvalidName,
		failure.CodeRepoInvalidName:
		return 2
	default:
		return 1
	}
}
