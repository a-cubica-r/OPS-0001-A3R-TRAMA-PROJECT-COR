package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func TestBuiltinLocalEditKept(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	target := filepath.Join(root, "repos", "api", ".claude", "commands", "cmd-trama-normalize.md")
	if err := os.WriteFile(target, []byte("edited builtin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == "W_LOCAL_EDIT" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want W_LOCAL_EDIT", result.Warnings)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "edited builtin\n" {
		t.Errorf("edited builtin = %q %v", data, err)
	}
}

func TestBuiltinsToggleAndOverride(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	for _, name := range []string{"claude", "opencode"} {
		if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: name, URLPolicy: allowFile}); err != nil {
			t.Fatalf("AddAgent %s: %v", name, err)
		}
	}
	targets := []string{
		filepath.Join(root, "repos", "api", ".claude", "commands", "cmd-trama-normalize.md"),
		filepath.Join(root, "repos", "api", ".opencode", "commands", "cmd-trama-normalize.md"),
	}
	for _, target := range targets {
		if _, err := os.Stat(target); err != nil {
			t.Fatalf("builtin was not materialized: %v", err)
		}
	}

	statuses, err := ops.ListBuiltins(root)
	if err != nil {
		t.Fatalf("ListBuiltins: %v", err)
	}
	found := false
	for _, status := range statuses {
		if status.Name == "cmd-trama-normalize" {
			found = true
			if status.Disabled || status.Overridden || status.Version == "" {
				t.Errorf("status = %+v", status)
			}
		}
	}
	if !found {
		t.Fatal("cmd-trama-normalize is not listed")
	}

	status, _, err := ops.SetBuiltinEnabled(r, root, "cmd-trama-normalize", false, allowFile)
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if !status.Disabled {
		t.Errorf("status = %+v", status)
	}
	for _, target := range targets {
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("%s survived disable", target)
		}
	}
	if _, _, err := ops.SetBuiltinEnabled(r, root, "cmd-trama-normalize", true, allowFile); err != nil {
		t.Fatalf("enable: %v", err)
	}
	for _, target := range targets {
		if _, err := os.Stat(target); err != nil {
			t.Errorf("%s was not restored: %v", target, err)
		}
	}

	write(t, loom, "knowledge/main/commands/cmd-trama-normalize.md",
		"---\nname: cmd-trama-normalize\ndescription: Loom override\n---\nLOOM OVERRIDE\n")
	if _, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile}); err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	data, err := os.ReadFile(targets[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "LOOM OVERRIDE") {
		t.Errorf("loom command did not win: %q", data)
	}
	report, err := ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	found = false
	for _, finding := range report.Findings {
		if finding.Code == ops.DoctorBuiltinOverridden && finding.Params["name"] == "cmd-trama-normalize" {
			found = true
		}
	}
	if !found {
		t.Errorf("findings = %+v, want builtin.overridden", report.Findings)
	}
}
