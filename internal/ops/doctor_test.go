package ops_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

func writePointer(t *testing.T, repo, loom string) {
	t.Helper()
	pointer := format.Pointer{Format: 1, Loom: loom}
	if err := store.WriteJSON(filepath.Join(repo, ".trama-loomref.json"), pointer); err != nil {
		t.Fatal(err)
	}
}

func probeFor(t *testing.T) func(driver.Probe) (string, error) {
	t.Helper()
	return func(probe driver.Probe) (string, error) {
		switch probe.Exe {
		case "claude":
			return "2.1.268 (Claude Code)", nil
		case "opencode":
			return "2.5.0", nil
		default:
			return "", os.ErrNotExist
		}
	}
}

func TestDoctor(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	for _, name := range []string{"api", "bot"} {
		writePointer(t, filepath.Join(root, "repos", name), "https://github.com/x/loom")
	}

	api := filepath.Join(root, "repos", "api")
	write(t, api, "CLAUDE.md", "user tracked\n")
	run(t, r, api, "add", "CLAUDE.md")
	run(t, r, api, "commit", "-m", "user CLAUDE.md")

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "repos", "bot"), ".opencode/skills/ghost/SKILL.md", "# ghost\n")

	report, err := ops.Doctor(r, ops.DoctorOptions{
		Root:      root,
		URLPolicy: allowFile,
		Probe:     probeFor(t),
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !report.LinkDir {
		t.Error("LinkDir = false")
	}
	if len(report.Versions) != 2 {
		t.Fatalf("versions = %+v", report.Versions)
	}
	if report.Versions[0].Name != "claude" || report.Versions[0].Status != "ok" || report.Versions[0].Found != "2.1.268" {
		t.Errorf("claude version = %+v", report.Versions[0])
	}
	if report.Versions[1].Name != "opencode" || report.Versions[1].Status != "newer" {
		t.Errorf("opencode version = %+v", report.Versions[1])
	}

	codes := map[string]bool{}
	for _, finding := range report.Findings {
		codes[finding.Code] = true
	}
	if !codes[ops.DoctorTargetTracked] {
		t.Errorf("findings = %+v, want a tracked target", report.Findings)
	}
	if !codes[ops.DoctorTargetUnexpected] {
		t.Errorf("findings = %+v, want an unexpected target", report.Findings)
	}
	if !codes[ops.DoctorDuplicateSkills] {
		t.Errorf("findings = %+v, want the duplicate note", report.Findings)
	}
	if codes[ops.DoctorPointerMissing] || codes[ops.DoctorRepoMissing] {
		t.Errorf("unexpected pointer findings: %+v", report.Findings)
	}
}

func TestDoctorPointersAndMissingRepo(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)

	report, err := ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	var missing int
	for _, finding := range report.Findings {
		if finding.Code == ops.DoctorPointerMissing {
			missing++
		}
	}
	if missing != 2 {
		t.Errorf("pointer missing findings = %d, want 2: %+v", missing, report.Findings)
	}

	if err := os.RemoveAll(filepath.Join(root, "repos", "bot")); err != nil {
		t.Fatal(err)
	}
	report, err = ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == ops.DoctorRepoMissing && finding.Params["repo"] == "bot" {
			found = true
		}
	}
	if !found {
		t.Errorf("findings = %+v, want a missing bot clone", report.Findings)
	}
}

func TestDoctorPointerForeign(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	writePointer(t, filepath.Join(root, "repos", "api"), "https://github.com/x/other")
	writePointer(t, filepath.Join(root, "repos", "bot"), "https://github.com/x/loom")

	report, err := ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == ops.DoctorPointerForeign && finding.Params["repo"] == "api" {
			found = true
			if finding.Params["loom"] != "https://github.com/x/other" {
				t.Errorf("loom param = %q", finding.Params["loom"])
			}
		}
	}
	if !found {
		t.Errorf("findings = %+v, want a foreign pointer", report.Findings)
	}
}

func TestDoctorWithoutAgents(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	for _, name := range []string{"api", "bot"} {
		writePointer(t, filepath.Join(root, "repos", name), "https://github.com/x/loom")
	}

	report, err := ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 {
		t.Errorf("findings = %+v, want none", report.Findings)
	}
	if len(report.Versions) != 0 {
		t.Errorf("versions = %+v, want none", report.Versions)
	}
}
