package ops_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func writeMCP(t *testing.T, root, name, body string) {
	t.Helper()
	write(t, filepath.Join(root, "loom"), filepath.Join("knowledge", "main", "mcp", name+".json"), body)
}

func TestMCPLocalTrustedMaterializesBothAgents(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{
  "format": 1,
  "type": "local",
  "command": "npx",
  "args": ["-y", "server"],
  "env": {"DB_HOST": "${DB_HOST}"},
  "repos": ["api"]
}`)

	asked := 0
	confirm := func(request mcp.TrustRequest) (bool, error) {
		asked++
		if request.Name != "db" || request.Command != "npx" {
			t.Errorf("request = %+v", request)
		}
		return true, nil
	}
	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux", Confirm: confirm}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent claude: %v", err)
	}
	if asked != 1 {
		t.Fatalf("asked = %d", asked)
	}
	if len(result.Warnings) != 0 {
		t.Errorf("warnings = %+v", result.Warnings)
	}
	claudeFile := filepath.Join(root, "repos", "api", ".mcp.json")
	data, err := os.ReadFile(claudeFile)
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	var claude struct {
		MCPServers map[string]struct {
			Command string            `json:"command"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &claude); err != nil {
		t.Fatalf("claude json: %v", err)
	}
	if claude.MCPServers["db"].Command != "npx" || claude.MCPServers["db"].Env["DB_HOST"] != "${DB_HOST}" {
		t.Errorf("claude entry = %+v", claude.MCPServers["db"])
	}

	noAsk := func(mcp.TrustRequest) (bool, error) {
		t.Error("an already trusted server asked again")
		return false, nil
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", MCP: ops.MCPOptions{GOOS: "linux", Confirm: noAsk}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent opencode: %v", err)
	}
	openData, err := os.ReadFile(filepath.Join(root, "repos", "api", "opencode.json"))
	if err != nil {
		t.Fatalf("opencode.json: %v", err)
	}
	var open map[string]json.RawMessage
	if err := json.Unmarshal(openData, &open); err != nil {
		t.Fatalf("opencode json: %v", err)
	}
	var section struct {
		Servers map[string]struct {
			Command     []string          `json:"command"`
			Environment map[string]string `json:"environment"`
		} `json:"servers"`
	}
	if err := json.Unmarshal(open["mcp"], &section); err != nil {
		t.Fatalf("mcp section: %v", err)
	}
	if got := section.Servers["db"].Command; len(got) != 3 || got[0] != "npx" {
		t.Errorf("opencode command = %v", got)
	}
	if section.Servers["db"].Environment["DB_HOST"] != "{env:DB_HOST}" {
		t.Errorf("opencode env = %v", section.Servers["db"].Environment)
	}
}

func TestMCPUntrustedIsSkipped(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{"format":1,"type":"local","command":"npx","repos":["api"]}`)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Fatal(".mcp.json was materialized without trust")
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPUntrusted {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
}

func TestMCPOSFilterSelectsMaterialization(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "win", `{"format":1,"type":"remote","url":"https://win.example.com/mcp","os":["windows"],"repos":["api"]}`)
	writeMCP(t, root, "lin", `{"format":1,"type":"remote","url":"https://lin.example.com/mcp","os":["linux"],"repos":["api"]}`)

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	if !strings.Contains(string(data), `"lin"`) || strings.Contains(string(data), `"win"`) {
		t.Errorf(".mcp.json = %s", data)
	}

	statuses, _, err := ops.ListMCP(root, allowFile)
	if err != nil {
		t.Fatalf("ListMCP: %v", err)
	}
	oses := map[string][]string{}
	for _, status := range statuses {
		oses[status.Name] = status.OS
	}
	if len(oses["win"]) != 1 || oses["win"][0] != "windows" || len(oses["lin"]) != 1 || oses["lin"][0] != "linux" {
		t.Errorf("os column = %+v", oses)
	}
}

func TestMCPUnknownOSIsInvalid(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "bad", `{"format":1,"type":"remote","url":"https://x/mcp","os":["plan9"],"repos":["api"]}`)

	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPInvalid && warning.Params["name"] == "bad" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
}

func TestMCPLoomTokenIsResolved(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "tool", `{
  "format": 1,
  "type": "local",
  "command": "${TRAMA_LOOM}/bin/tool",
  "args": ["--root", "${TRAMA_LOOM}"],
  "repos": ["api"]
}`)
	loomDir := filepath.Join(root, "loom")
	var asked mcp.TrustRequest
	confirm := func(request mcp.TrustRequest) (bool, error) {
		asked = request
		return true, nil
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", MCP: ops.MCPOptions{GOOS: "linux", Confirm: confirm}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent claude: %v", err)
	}
	if asked.Command != loomDir+"/bin/tool" {
		t.Errorf("trust command = %q", asked.Command)
	}
	if len(asked.Args) != 2 || asked.Args[1] != loomDir {
		t.Errorf("trust args = %v", asked.Args)
	}

	var claude struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	if err := json.Unmarshal(data, &claude); err != nil {
		t.Fatalf("json: %v", err)
	}
	entry := claude.MCPServers["tool"]
	if entry.Command != loomDir+"/bin/tool" || len(entry.Args) != 2 || entry.Args[1] != loomDir {
		t.Errorf("claude entry = %+v", entry)
	}
	if strings.Contains(string(data), "TRAMA_LOOM") {
		t.Errorf("unresolved token in .mcp.json: %s", data)
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", MCP: ops.MCPOptions{GOOS: "linux"}, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent opencode: %v", err)
	}
	open, err := os.ReadFile(filepath.Join(root, "repos", "api", "opencode.json"))
	if err != nil {
		t.Fatalf("opencode.json: %v", err)
	}
	if strings.Contains(string(open), "TRAMA_LOOM") || strings.Contains(string(open), "{env:TRAMA_LOOM}") {
		t.Errorf("unresolved token in opencode.json: %s", open)
	}
	if !strings.Contains(string(open), strings.ReplaceAll(loomDir, `\`, `\\`)) {
		t.Errorf("resolved loom path missing: %s", open)
	}
}

func TestDoctorMCPVarCharsKeepsValueOut(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	writeMCP(t, root, "remote", `{
  "format": 1,
  "type": "remote",
  "url": "https://example.com/mcp",
  "headers": {"Authorization": "${TOKEN}"},
  "repos": ["*"]
}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	secret := "p@$${x}%"
	report, err := ops.Doctor(r, ops.DoctorOptions{
		Root:       root,
		URLPolicy:  allowFile,
		EnvPresent: func(string) bool { return true },
		EnvValue:   func(string) (string, bool) { return secret, true },
		GOOS:       "linux",
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == ops.WMCPVarChars && finding.Params["name"] == "remote" && finding.Params["var"] == "TOKEN" {
			found = true
		}
		for _, value := range finding.Params {
			if strings.Contains(value, secret) {
				t.Fatalf("a finding leaked the value: %+v", finding)
			}
		}
	}
	if !found {
		t.Errorf("findings = %+v, want W_MCP_VAR_CHARS", report.Findings)
	}
}

func TestMCPDisableAndEnable(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "remote", `{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["api"]}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	claudeFile := filepath.Join(root, "repos", "api", ".mcp.json")
	if _, err := os.Stat(claudeFile); err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}

	if _, err := ops.SetMCPEnabled(r, ops.MCPStateOptions{
		Root: root, Name: "remote", Enable: false, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := os.Stat(claudeFile); !os.IsNotExist(err) {
		t.Fatal(".mcp.json was not removed on disable")
	}

	if _, err := ops.SetMCPEnabled(r, ops.MCPStateOptions{
		Root: root, Name: "remote", Enable: true, URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if _, err := os.Stat(claudeFile); err != nil {
		t.Fatalf(".mcp.json was not restored: %v", err)
	}

	if _, err := ops.SetMCPEnabled(r, ops.MCPStateOptions{
		Root: root, Name: "nope", Enable: true, URLPolicy: allowFile,
	}); !failure.Is(err, failure.CodeMCPUnknown) {
		t.Fatalf("unknown server error = %v", err)
	}
}

func TestMCPListAndUnknownRepo(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	writeMCP(t, root, "db", `{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["missing"]}`)

	statuses, warnings, err := ops.ListMCP(root, allowFile)
	if err != nil {
		t.Fatalf("ListMCP: %v", err)
	}
	if len(statuses) != 1 || statuses[0].Name != "db" || !statuses[0].Trusted {
		t.Fatalf("statuses = %+v", statuses)
	}
	found := false
	for _, warning := range warnings {
		if warning.Code == ops.WMCPUnknownRepo && warning.Params["repo"] == "missing" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", warnings)
	}
}

func TestMCPSecretSuspectBlocksPush(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "db", `{"format":1,"type":"local","command":"npx","env":{"DB_HOST":"literal"}}`)

	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if !failure.Is(err, failure.CodeLoomSecretSuspect) {
		t.Fatalf("PushLoom error = %v", err)
	}
}

func TestMCPDoctorFindings(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{"format":1,"type":"local","command":"definitely-missing","env":{"DB_HOST":"${DB_HOST}"},"repos":["api"]}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}

	report, err := ops.Doctor(r, ops.DoctorOptions{
		Root: root, URLPolicy: allowFile,
		Probe:      func(driver.Probe) (string, error) { return "2.4.3", nil },
		EnvPresent: func(string) bool { return false },
		LookPath:   func(string) (string, error) { return "", errors.New("missing") },
		GOOS:       "windows",
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	codes := map[string]bool{}
	for _, finding := range report.Findings {
		codes[finding.Code] = true
	}
	for _, want := range []string{ops.WMCPVarMissing, ops.WMCPExeMissing, ops.DoctorMCPRestart} {
		if !codes[want] {
			t.Errorf("missing finding %s in %+v", want, report.Findings)
		}
	}
}

func TestMCPImportConvertsValues(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	repoDir := filepath.Join(root, "repos", "api")
	write(t, repoDir, ".mcp.json", `{"mcpServers":{"posgrados-railway":{"command":"npx","args":["-y","server"],"env":{"MYSQL_HOST":"real-host","MYSQL_PASSWORD":"${EXISTING}"}}}}`)
	write(t, repoDir, "opencode.json", `{"instructions":["AGENTS.md"],"mcp":{"servers":{"remote":{"type":"remote","url":"https://example.com/mcp","headers":{"Authorization":"Bearer literal"}}}}}`)

	result, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", As: "knowledge", Clean: "no", URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	canonical := filepath.Join(root, "loom", "knowledge", "main", "mcp", "posgrados-railway.json")
	data, err := os.ReadFile(canonical)
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	def, err := mcp.Parse(data)
	if err != nil {
		t.Fatalf("canonical parse: %v", err)
	}
	if def.Env["MYSQL_HOST"] != "${POSGRADOS_RAILWAY_MYSQL_HOST}" || def.Env["MYSQL_PASSWORD"] != "${EXISTING}" {
		t.Errorf("env = %v", def.Env)
	}
	if !contains(result.MCPVars, "POSGRADOS_RAILWAY_MYSQL_HOST") {
		t.Errorf("vars = %v", result.MCPVars)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Error("the raw .mcp.json reached the loom")
	}
	importedOpen, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "api", "opencode.json"))
	if err != nil {
		t.Fatalf("imported opencode.json: %v", err)
	}
	if strings.Contains(string(importedOpen), "Bearer literal") || strings.Contains(string(importedOpen), `"mcp"`) {
		t.Errorf("the mcp section reached the copied opencode.json: %s", importedOpen)
	}
	loomDir := filepath.Join(root, "loom")
	err = filepath.WalkDir(loomDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "real-host") || strings.Contains(string(data), "Bearer literal") {
			t.Errorf("a literal MCP value reached %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRepoRemoveWarnsAboutMCP(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["api"]}`)
	result, err := ops.RemoveRepo(r, ops.RepoOptions{Root: root, Name: "api", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("RemoveRepo: %v", err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPRepoReferenced && warning.Params["repo"] == "api" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
}

func TestMCPSecretSuspectOAuthBlocksPush(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "db", `{"format":1,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"literal"}}}`)

	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if !failure.Is(err, failure.CodeLoomSecretSuspect) {
		t.Fatalf("PushLoom error = %v", err)
	}
}

func TestMCPInvalidOverrideIsSkipped(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	bare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, root, "db", `{"format":1,"type":"local","command":"npx","repos":["api"],"claude":{"command":"other"}}`)
	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPInvalid {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Error("an invalid override was materialized")
	}
}

func TestMCPJoinSecondMemberTrustsOnItsOwn(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	first := newLoomProject(t, r, bare)
	apiBare := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: first, URL: fileURL(apiBare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	writeMCP(t, first, "db", `{"format":1,"type":"local","command":"npx","repos":["api"]}`)
	writeMCP(t, first, "remote", `{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["api"]}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: first, Name: "claude", URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	}); err != nil {
		t.Fatalf("AddAgent first: %v", err)
	}
	if _, err := pushLoom(t, r, first, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("pushLoom: %v", err)
	}

	parent := t.TempDir()
	joined, err := ops.JoinProject(r, ops.JoinProjectOptions{
		URL: fileURL(bare), Dir: parent, Version: "test", URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("JoinProject: %v", err)
	}
	root := joined.Root
	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent second: %v", err)
	}
	untrusted := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WMCPUntrusted {
			untrusted = true
		}
	}
	if !untrusted {
		t.Errorf("second member did not warn about trust: %+v", result.Warnings)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json: %v", err)
	}
	if strings.Contains(string(data), `"db"`) {
		t.Error("the local server was materialized without trust")
	}
	if !strings.Contains(string(data), `"remote"`) {
		t.Error("the remote server was not materialized")
	}

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	}); err != nil {
		t.Fatalf("AddAgent opencode: %v", err)
	}
	// The second member confirms the local server through project :link.
	linked, err := ops.LinkProject(r, ops.ProjectLinkOptions{
		Root: root, URLPolicy: allowFile,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: func(mcp.TrustRequest) (bool, error) { return true, nil }},
	})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	_ = linked
	data, err = os.ReadFile(filepath.Join(root, "repos", "api", ".mcp.json"))
	if err != nil {
		t.Fatalf(".mcp.json after trust: %v", err)
	}
	if !strings.Contains(string(data), `"db"`) {
		t.Errorf("the trusted local server was not materialized: %s", data)
	}
}

func TestDetectOpenCodeMajor(t *testing.T) {
	cases := map[string]int{
		"1.2.3": 1,
		"2.4.3": 2,
		"":      0,
	}
	for output, want := range cases {
		probe := func(driver.Probe) (string, error) { return output, nil }
		if got := ops.DetectOpenCodeMajor(probe); got != want {
			t.Errorf("DetectOpenCodeMajor(%q) = %d, want %d", output, got, want)
		}
	}
	if got := ops.DetectOpenCodeMajor(nil); got != 0 {
		t.Errorf("DetectOpenCodeMajor(nil) = %d", got)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
