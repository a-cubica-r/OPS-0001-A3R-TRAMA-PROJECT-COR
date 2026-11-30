// Package cli implements the command-line dispatch. It is the only package
// that writes to the output and fixes the process exit code.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/project"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
	"github.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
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
	if loadErr != nil {
		warnConfigIgnored(stderr, lang, configPath, loadErr)
	}

	switch {
	case inv.Global.Help:
		writeHelp(stdout, lang)
		return 0
	case inv.Global.Version:
		writeVersion(stdout, lang)
		return 0
	case parseErr != nil:
		return fail(stderr, lang, parseErr)
	case inv.Subject == "" || len(inv.Actions) == 0:
		writeHelp(stdout, lang)
		return 0
	}

	if inv.Subject == "config" && inv.Actions[0].Name == "lang" {
		return runConfigLang(inv.Actions[0], dir, dirErr, loadErr, configPath, cfg, lang, origin, stdout, stderr)
	}
	if inv.Subject == "project" && inv.Actions[0].Name == "new" {
		return runProjectNew(inv.Actions[0], lang, stdout, stderr, policy)
	}
	if inv.Subject == "project" && inv.Actions[0].Name == "join" {
		return runProjectJoin(inv.Actions[0], lang, stdout, stderr, policy)
	}
	if inv.Subject == "project" {
		switch inv.Actions[0].Name {
		case "link":
			return runProjectLink(inv.Actions[0], lang, stdout, stderr, policy)
		case "unlink":
			return runProjectUnlink(lang, stdout, stderr)
		case "status":
			return runProjectStatus(lang, stdout, stderr, policy)
		case "doctor":
			return runProjectDoctor(lang, stdout, stderr, policy)
		}
	}
	if inv.Subject == "repo" {
		switch inv.Actions[0].Name {
		case "add":
			return runRepoAdd(inv.Actions[0], lang, stdout, stderr, policy)
		case "fetch":
			return runRepoFetch(lang, stdout, stderr, policy)
		case "list":
			return runRepoList(lang, stdout, stderr, policy)
		case "remove":
			return runRepoRemove(inv.Actions[0], lang, stdout, stderr, policy)
		}
	}
	if inv.Subject == "agent" {
		switch inv.Actions[0].Name {
		case "add":
			return runAgentAdd(inv.Actions[0], lang, stdout, stderr, policy)
		case "remove":
			return runAgentRemove(inv.Actions[0], lang, stdout, stderr)
		case "list":
			return runAgentList(lang, stdout, stderr)
		}
	}

	action := inv.Actions[0]
	return fail(stderr, lang, failure.New(failure.CodeCLINotImplemented, "error.cli.not_implemented",
		map[string]string{"subject": inv.Subject, "action": ":" + action.Name}))
}

// runProjectNew creates a project and its loom in the current directory.
func runProjectNew(action grammar.Action, lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}
	remote := action.Mod("loom-remote")

	cwd, err := os.Getwd()
	if err != nil {
		return fail(stderr, lang, err)
	}

	runner, err := gitx.New(os.Environ)
	if err != nil {
		return fail(stderr, lang, err)
	}

	result, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name:       name,
		Dir:        cwd,
		LoomRemote: remote,
		Version:    version.Version,
		URLPolicy:  policy,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(lang, "cli.project.new.done", map[string]string{"path": result.Root}))
	if result.RemoteConfigured {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.new.remote", map[string]string{"url": remote}))
	}
	return 0
}

// runProjectLink re-materializes every active agent.
func runProjectLink(action grammar.Action, lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}
	result, err := ops.LinkProject(runner, ops.ProjectLinkOptions{
		Root:        root,
		Missing:     action.Mod("missing"),
		Interactive: stdinIsTerminal(),
		Confirm:     confirmMissing(lang, stderr),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}
	if result.Agents == 0 {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.link.none", nil))
		return 0
	}
	fmt.Fprintln(stdout, i18n.T(lang, "cli.project.link.done", map[string]string{
		"agents":  strconv.Itoa(result.Agents),
		"entries": strconv.Itoa(result.Entries),
	}))
	writeMaterializeWarnings(stderr, lang, result.Warnings)
	return 0
}

// runProjectUnlink removes every materialization and keeps the agents active.
func runProjectUnlink(lang string, stdout, stderr io.Writer) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}
	result, err := ops.UnlinkProject(runner, root)
	if err != nil {
		return fail(stderr, lang, err)
	}
	if result.Agents == 0 {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.unlink.none", nil))
		return 0
	}
	fmt.Fprintln(stdout, i18n.T(lang, "cli.project.unlink.done", map[string]string{
		"agents": strconv.Itoa(result.Agents),
	}))
	writeMaterializeWarnings(stderr, lang, result.Warnings)
	return 0
}

// runProjectStatus prints the offline status of the loom, repos and agents.
func runProjectStatus(lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}
	status, err := ops.StatusProject(runner, root, policy)
	if err != nil {
		return fail(stderr, lang, err)
	}

	branch := status.Branch
	if branch == "" {
		branch = i18n.T(lang, "cli.value.none", nil)
	}
	loomState := i18n.T(lang, "cli.project.status.clean", nil)
	if status.Dirty {
		loomState = i18n.T(lang, "cli.project.status.dirty", nil)
	}
	fmt.Fprintln(stdout, i18n.T(lang, "cli.project.status.loom", map[string]string{
		"branch": branch,
		"state":  loomState,
	}))

	for _, repo := range status.Repos {
		state := i18n.T(lang, "cli.project.status.missing", nil)
		if repo.Present {
			state = i18n.T(lang, "cli.project.status.present", nil)
		}
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.status.repo", map[string]string{
			"name":  repo.Name,
			"state": state,
		}))
	}

	if len(status.Agents) == 0 {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.status.no_agents", nil))
		return 0
	}
	for _, agent := range status.Agents {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.status.agent", map[string]string{
			"agent":   agent.Name,
			"ok":      strconv.Itoa(agent.OK),
			"missing": strconv.Itoa(agent.Missing),
			"edited":  strconv.Itoa(agent.Edited),
			"broken":  strconv.Itoa(agent.Broken),
		}))
	}
	return 0
}

// runProjectDoctor prints the diagnostics. Findings are notices, not errors.
func runProjectDoctor(lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}
	report, err := ops.Doctor(runner, ops.DoctorOptions{
		Root:      root,
		URLPolicy: policy,
		Probe:     doctorProbe,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}

	yes, no := i18n.T(lang, "cli.yes", nil), i18n.T(lang, "cli.no", nil)
	dirLink, fileLink := no, no
	if report.LinkDir {
		dirLink = yes
	}
	if report.LinkFile {
		fileLink = yes
	}
	fmt.Fprintln(stdout, i18n.T(lang, "cli.project.doctor.links", map[string]string{
		"dir":  dirLink,
		"file": fileLink,
	}))

	for _, version := range report.Versions {
		if version.Found == "" {
			fmt.Fprintln(stdout, i18n.T(lang, "cli.project.doctor.version_unknown", map[string]string{
				"agent": version.Name,
			}))
			continue
		}
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.doctor.version", map[string]string{
			"agent":  version.Name,
			"found":  version.Found,
			"status": i18n.T(lang, "cli.version."+version.Status, nil),
		}))
	}

	for _, finding := range report.Findings {
		fmt.Fprintln(stdout, i18n.T(lang, doctorKey(finding.Code), finding.Params))
	}
	if len(report.Findings) == 0 {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.project.doctor.ok", nil))
	}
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
	default:
		return code
	}
}

// runRepoAdd clones a repository and records it in the loom manifest.
func runRepoAdd(action grammar.Action, lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	url := ""
	if action.Arg != nil {
		url = *action.Arg
	}

	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}

	result, err := ops.AddRepo(runner, ops.AddRepoOptions{
		Root:        root,
		Name:        action.Mod("name"),
		URL:         url,
		Interactive: stdinIsTerminal(),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.add.done", map[string]string{
		"name": result.Name,
		"path": result.Path,
	}))
	fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.manifest.local", nil))
	writeWarnings(stderr, lang, result.Warnings)
	return 0
}

// runRepoList prints every manifest entry and whether its clone exists.
func runRepoList(lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	cwd, err := os.Getwd()
	if err != nil {
		return fail(stderr, lang, err)
	}
	root, err := project.Locate(cwd)
	if err != nil {
		return fail(stderr, lang, err)
	}

	repos, err := ops.ListRepos(ops.RepoOptions{Root: root, URLPolicy: policy})
	if err != nil {
		return fail(stderr, lang, err)
	}
	if len(repos) == 0 {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.list.empty", nil))
		return 0
	}

	for _, repo := range repos {
		clone := i18n.T(lang, "cli.repo.list.clone.missing", nil)
		if repo.Clone {
			clone = i18n.T(lang, "cli.repo.list.clone.present", nil)
		}
		fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.list.entry", map[string]string{
			"name":   repo.Name,
			"url":    repo.URL,
			"branch": repo.Branch,
			"clone":  clone,
		}))
	}
	return 0
}

// runRepoRemove drops the pointer and the manifest entry, keeping the clone.
func runRepoRemove(action grammar.Action, lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}

	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}

	result, err := ops.RemoveRepo(runner, ops.RepoOptions{
		Root:        root,
		Name:        name,
		Interactive: stdinIsTerminal(),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.remove.done", map[string]string{"name": result.Name}))
	if result.CloneKept {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.remove.clone_kept", map[string]string{"path": result.Path}))
	} else {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.remove.no_clone", nil))
	}
	fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.manifest.local", nil))
	writeWarnings(stderr, lang, result.Warnings)
	return 0
}

// runProjectJoin clones a loom (or discovers it from a code repo) and builds
// the local project with every repository in the manifest.
func runProjectJoin(action grammar.Action, lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	url := ""
	if action.Arg != nil {
		url = *action.Arg
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fail(stderr, lang, err)
	}
	dir := action.Mod("dir")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(cwd, dir)
	}

	runner, err := gitx.New(os.Environ)
	if err != nil {
		return fail(stderr, lang, err)
	}

	result, err := ops.JoinProject(runner, ops.JoinProjectOptions{
		URL:         url,
		Dir:         dir,
		From:        action.Mod("from"),
		Interactive: stdinIsTerminal(),
		Version:     version.Version,
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(lang, "cli.project.join.done", map[string]string{"path": result.Root}))
	return reportFetched(lang, result.Repos, stdout, stderr)
}

// runRepoFetch clones the manifest repositories whose folder is missing.
func runRepoFetch(lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}

	results, err := ops.FetchRepos(runner, ops.RepoOptions{
		Root:        root,
		Interactive: stdinIsTerminal(),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}
	if len(results) == 0 {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.fetch.none", nil))
		return 0
	}
	return reportFetched(lang, results, stdout, stderr)
}

// reportFetched prints successful clones and each clone failure; any failure
// makes the command exit with 1.
func reportFetched(lang string, repos []ops.FetchResult, stdout, stderr io.Writer) int {
	failed := 0
	for _, repo := range repos {
		if repo.Err != nil {
			printFailure(stderr, lang, repo.Err)
			failed++
			continue
		}
		if repo.Cloned {
			fmt.Fprintln(stdout, i18n.T(lang, "cli.repo.fetch.done", map[string]string{
				"name": repo.Name,
				"path": repo.Path,
			}))
		}
	}
	if failed > 0 {
		fmt.Fprintln(stderr, i18n.T(lang, "cli.repo.fetch.failed", map[string]string{
			"count": strconv.Itoa(failed),
		}))
		return 1
	}
	return 0
}

// confirmMissing asks once, on stderr, whether to clone the missing repos.
func confirmMissing(lang string, stderr io.Writer) func([]string) (bool, error) {
	return func(missing []string) (bool, error) {
		fmt.Fprintln(stderr, i18n.T(lang, "cli.repo.missing.list", map[string]string{
			"repos": strings.Join(missing, ", "),
		}))
		fmt.Fprintln(stderr, i18n.T(lang, "cli.repo.missing.ask", nil))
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
func runAgentAdd(action grammar.Action, lang string, stdout, stderr io.Writer, policy urlnorm.Policy) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}
	_, reposSet := action.Modifiers["repos"]

	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}
	result, err := ops.AddAgent(runner, ops.AgentAddOptions{
		Root:        root,
		Name:        name,
		Mode:        action.Mod("mode"),
		Repos:       action.Mod("repos"),
		ReposSet:    reposSet,
		Missing:     action.Mod("missing"),
		Interactive: stdinIsTerminal(),
		Confirm:     confirmMissing(lang, stderr),
		URLPolicy:   policy,
	})
	if err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(lang, "cli.agent.add.done", map[string]string{
		"agent": result.Name,
		"mode":  modeName(lang, result.Mode),
	}))
	if result.Mode == "repo" {
		if len(result.Repos) == 0 {
			fmt.Fprintln(stdout, i18n.T(lang, "cli.agent.add.no_repos", nil))
		} else {
			fmt.Fprintln(stdout, i18n.T(lang, "cli.agent.add.repos", map[string]string{
				"repos": strings.Join(result.Repos, ", "),
			}))
		}
	}
	if result.Name == "claude" {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.agent.add.claude_imports", nil))
	}
	writeMaterializeWarnings(stderr, lang, result.Warnings)
	return 0
}

// runAgentRemove deactivates an agent and undoes its materializations.
func runAgentRemove(action grammar.Action, lang string, stdout, stderr io.Writer) int {
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}

	runner, root, err := openProject()
	if err != nil {
		return fail(stderr, lang, err)
	}
	result, err := ops.RemoveAgent(runner, root, name)
	if err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(lang, "cli.agent.remove.done", map[string]string{"agent": result.Name}))
	writeMaterializeWarnings(stderr, lang, result.Warnings)
	return 0
}

// runAgentList prints declared and active agents.
func runAgentList(lang string, stdout, stderr io.Writer) int {
	cwd, err := os.Getwd()
	if err != nil {
		return fail(stderr, lang, err)
	}
	root, err := project.Locate(cwd)
	if err != nil {
		return fail(stderr, lang, err)
	}
	agents, err := ops.ListAgents(root)
	if err != nil {
		return fail(stderr, lang, err)
	}
	if len(agents) == 0 {
		fmt.Fprintln(stdout, i18n.T(lang, "cli.agent.list.empty", nil))
		return 0
	}

	for _, agent := range agents {
		stateKey := "cli.agent.list.inactive"
		mode := i18n.T(lang, "cli.value.none", nil)
		repos := i18n.T(lang, "cli.value.none", nil)
		if agent.Active {
			stateKey = "cli.agent.list.active"
			mode = modeName(lang, agent.Mode)
			repos = agent.Repos
		}
		fmt.Fprintln(stdout, i18n.T(lang, "cli.agent.list.entry", map[string]string{
			"agent": agent.Name,
			"state": i18n.T(lang, stateKey, nil),
			"mode":  mode,
			"repos": repos,
		}))
	}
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
func writeMaterializeWarnings(stderr io.Writer, lang string, warnings []materialize.Warning) {
	for _, warning := range warnings {
		switch warning.Code {
		case materialize.WTargetTracked:
			fmt.Fprintln(stderr, i18n.T(lang, "warn.target.tracked", warning.Params))
		case materialize.WTargetExists:
			fmt.Fprintln(stderr, i18n.T(lang, "warn.target.exists", warning.Params))
		case materialize.WLocalEdit:
			fmt.Fprintln(stderr, i18n.T(lang, "warn.local_edit", warning.Params))
		case materialize.WStrategyFallback:
			params := map[string]string{
				"path": warning.Params["path"],
				"from": strategyName(lang, warning.Params["from"]),
				"to":   strategyName(lang, warning.Params["to"]),
			}
			fmt.Fprintln(stderr, i18n.T(lang, "warn.strategy.fallback", params))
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
func writeWarnings(stderr io.Writer, lang string, warnings []ops.Warning) {
	for _, warning := range warnings {
		switch warning.Code {
		case guard.WarningPushSkipped:
			fmt.Fprintln(stderr, i18n.T(lang, "warn.push_skipped", map[string]string{
				"reason": pushReason(lang, warning.Reason),
			}))
		case ops.WarningPublicRepoPrivateLoom:
			fmt.Fprintln(stderr, i18n.T(lang, "warn.public_repo_private_loom", nil))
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
func runConfigLang(action grammar.Action, dir string, dirErr, loadErr error, configPath string, cfg config.Config, lang string, origin config.Origin, stdout, stderr io.Writer) int {
	if action.Arg == nil {
		originText := i18n.T(lang, "cli.lang.origin."+string(origin), nil)
		fmt.Fprintln(stdout, i18n.T(lang, "cli.lang.show", map[string]string{
			"lang":   lang,
			"origin": originText,
		}))
		return 0
	}

	value := *action.Arg
	if !i18n.Supported(value) {
		return fail(stderr, lang, failure.New(failure.CodeConfigInvalidLang, "error.config.invalid_lang",
			map[string]string{"lang": value}))
	}
	if dirErr != nil {
		return fail(stderr, lang, dirErr)
	}
	if loadErr != nil {
		if failure.Is(loadErr, failure.CodeFormatNewer) {
			return fail(stderr, lang, loadErr)
		}
		return fail(stderr, lang, failure.New(failure.CodeConfigUnreadable, "error.config.unreadable",
			map[string]string{"file": configPath}))
	}

	if cfg.Format == 0 {
		cfg.Format = config.SupportedFormat
	}
	cfg.Lang = value
	if err := config.Save(dir, cfg); err != nil {
		return fail(stderr, lang, err)
	}

	fmt.Fprintln(stdout, i18n.T(value, "cli.lang.set", map[string]string{"lang": value}))
	return 0
}

// warnConfigIgnored writes one translated warning; the reason never repeats
// the path already shown by {file}.
func warnConfigIgnored(stderr io.Writer, lang, path string, err error) {
	fmt.Fprintln(stderr, i18n.T(lang, "cli.config.ignored", map[string]string{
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

// writeHelp prints the help text in lang.
func writeHelp(w io.Writer, lang string) {
	fmt.Fprintln(w, i18n.T(lang, "cli.help", nil))
}

// writeVersion prints the version in lang.
func writeVersion(w io.Writer, lang string) {
	fmt.Fprintln(w, i18n.T(lang, "cli.version", map[string]string{"version": version.Version}))
}

// fail prints a translated failure to stderr and returns its exit code.
func fail(stderr io.Writer, lang string, err error) int {
	printFailure(stderr, lang, err)

	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		return 1
	}
	return exitCode(ferr)
}

// printFailure writes one failure, translated when it carries a dictionary key.
func printFailure(stderr io.Writer, lang string, err error) {
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		fmt.Fprintln(stderr, err)
		return
	}

	fmt.Fprintln(stderr, i18n.T(lang, ferr.Key, ferr.Params))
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
		failure.CodeConfigInvalidLang,
		failure.CodeProjectInvalidName,
		failure.CodeRepoInvalidName:
		return 2
	default:
		return 1
	}
}
