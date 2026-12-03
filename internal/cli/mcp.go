package cli

import (
	"runtime"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// mcpOpenCodeMajor is injectable so tests never need a real OpenCode binary.
var mcpOpenCodeMajor = func() int { return ops.DetectOpenCodeMajor(ops.DefaultProbe) }

// mcpOptions builds the injected MCP decisions of one command. The trust
// prompt is only available on an interactive terminal.
func mcpOptions(lang string, p *ui.Printer, interactive bool) ops.MCPOptions {
	opts := ops.MCPOptions{GOOS: runtime.GOOS, OpenCodeMajor: mcpOpenCodeMajor()}
	if interactive {
		opts.Confirm = confirmMCP(lang, p)
	}
	return opts
}

// confirmMCP asks the trust question of SPEC §17.6 on stderr.
func confirmMCP(lang string, p *ui.Printer) mcp.Confirmer {
	return func(request mcp.TrustRequest) (bool, error) {
		command := strings.Join(append([]string{request.Command}, request.Args...), " ")
		p.Prompt(i18n.T(lang, "cli.mcp.trust.command", map[string]string{
			"name":    request.Name,
			"command": command,
		}))
		if len(request.Vars) > 0 {
			p.Prompt(i18n.T(lang, "cli.mcp.trust.vars", map[string]string{
				"vars": strings.Join(request.Vars, ", "),
			}))
		}
		p.Prompt(i18n.T(lang, "cli.mcp.trust.warning", nil))
		p.Prompt(i18n.T(lang, "cli.mcp.trust.ask", map[string]string{"name": request.Name}))
		return readYes(stdinReader)
	}
}

// writeMCPImport reports the canonical servers and the variables an import
// created, never their values.
func writeMCPImport(p *ui.Printer, lang string, servers, vars []string) {
	if len(servers) > 0 {
		p.Info(i18n.T(lang, "cli.import.mcp", map[string]string{
			"servers": strings.Join(servers, ", "),
		}))
	}
	if len(vars) > 0 {
		p.Info(i18n.T(lang, "cli.import.mcp.vars", map[string]string{
			"vars": strings.Join(vars, ", "),
		}))
	}
}

// runMCPList prints every valid server and its personal state.
func runMCPList(lang string, p *ui.Printer, policy urlnorm.Policy) int {
	_, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	statuses, warnings, err := ops.ListMCP(root, policy)
	if err != nil {
		return fail(p, lang, err)
	}
	writeMaterializeWarnings(p, lang, warnings)
	if len(statuses) == 0 {
		p.Info(i18n.T(lang, "cli.mcp.list.empty", nil))
		return 0
	}

	yes, no := i18n.T(lang, "cli.yes", nil), i18n.T(lang, "cli.no", nil)
	rows := [][]string{{
		i18n.T(lang, "cli.mcp.list.name", nil),
		i18n.T(lang, "cli.mcp.list.type", nil),
		i18n.T(lang, "cli.mcp.list.os", nil),
		i18n.T(lang, "cli.mcp.list.repos", nil),
		i18n.T(lang, "cli.mcp.list.target", nil),
		i18n.T(lang, "cli.mcp.list.references", nil),
		i18n.T(lang, "cli.mcp.list.trusted", nil),
		i18n.T(lang, "cli.mcp.list.disabled", nil),
		i18n.T(lang, "cli.mcp.list.agents", nil),
	}}
	for _, status := range statuses {
		trusted := i18n.T(lang, "cli.value.none", nil)
		if status.Type == mcp.TypeLocal {
			trusted = no
			if status.Trusted {
				trusted = yes
			}
		}
		disabled := no
		if status.Disabled {
			disabled = yes
		}
		oses := strings.Join(status.OS, ", ")
		if oses == "" {
			oses = i18n.T(lang, "cli.mcp.list.os.all", nil)
		}
		repos := strings.Join(status.Repos, ", ")
		refs := strings.Join(status.References, ", ")
		if refs == "" {
			refs = i18n.T(lang, "cli.value.none", nil)
		}
		agents := strings.Join(status.Agents, ", ")
		if agents == "" {
			agents = i18n.T(lang, "cli.value.none", nil)
		}
		rows = append(rows, []string{
			status.Name,
			status.Type,
			oses,
			repos,
			status.Target,
			refs,
			trusted,
			disabled,
			agents,
		})
	}
	p.Table(rows)
	return 0
}

// runMCPToggle records or removes the personal opt-out and re-materializes.
func runMCPToggle(action grammar.Action, enable bool, lang string, p *ui.Printer, policy urlnorm.Policy) int {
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
	interactive := stdinIsTerminal()
	result, err := ops.SetMCPEnabled(runner, ops.MCPStateOptions{
		Root:      root,
		Name:      name,
		Enable:    enable,
		MCP:       mcpOptions(lang, p, interactive),
		URLPolicy: policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}
	key := "cli.mcp.disable.done"
	if enable {
		key = "cli.mcp.enable.done"
	}
	p.OK(i18n.T(lang, key, map[string]string{"name": result.Name}))
	if result.Agents > 0 {
		p.Info(i18n.T(lang, "cli.mcp.relinked", map[string]string{
			"agents":  strconv.Itoa(result.Agents),
			"entries": strconv.Itoa(result.Entries),
		}))
	}
	writeMaterializeWarnings(p, lang, result.Warnings)
	return 0
}
