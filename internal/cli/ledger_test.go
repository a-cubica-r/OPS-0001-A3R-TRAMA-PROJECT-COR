package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestKnowledgeImportsAndSettleJSON(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Trama E2E\n\temail = trama@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })

	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "repos", "api"), "AGENTS.md", "# imported\n")

	if stdout, stderr, code := run("knowledge", ":import", "--from", "repo", "--clean", "no", "api"); code != 0 {
		t.Fatalf("knowledge :import = %q/%q/%d", stdout, stderr, code)
	}

	stdout, stderr, code := run("--json", "knowledge", ":imports")
	if code != 0 || stderr != "" {
		t.Fatalf("knowledge :imports = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK   bool                    `json:"ok"`
		Data []importLedgerEntryData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || len(envelope.Data) == 0 {
		t.Fatalf("imports = %+v", envelope)
	}
	path := envelope.Data[0].Path
	if path == "" || envelope.Data[0].Status != "pending" {
		t.Errorf("entry = %+v", envelope.Data[0])
	}

	stdout, stderr, code = run("--json", "knowledge", ":settle", path)
	if code != 0 || stderr != "" {
		t.Fatalf("knowledge :settle = %q/%q/%d", stdout, stderr, code)
	}
	var settleEnvelope struct {
		Data settleData `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &settleEnvelope); err != nil {
		t.Fatalf("settle json: %v\n%s", err, stdout)
	}
	settled := settleEnvelope.Data
	if settled.Settled != 1 || settled.Path != path {
		t.Errorf("settle = %+v", settled)
	}

	stdout, _, code = run("--json", "knowledge", ":settle", "knowledge/main/nope.md")
	if code == 0 {
		t.Errorf("unknown path did not fail: %s", stdout)
	}
}
