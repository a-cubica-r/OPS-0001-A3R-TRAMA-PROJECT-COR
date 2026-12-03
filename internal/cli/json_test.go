package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

func TestJSONEnvelope(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	runner, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	bare := filepath.Join(t.TempDir(), "loom.git")
	if _, err := runner.Run(context.Background(), "", gitx.Opts{}, "init", "--bare", "-b", "main", bare); err != nil {
		t.Fatal(err)
	}
	project, err := ops.NewProject(runner, ops.ProjectNewOptions{
		Name: "demo", Dir: t.TempDir(), LoomRemote: fileURLOf(bare), URLPolicy: urlnorm.Policy{AllowFile: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	loom := filepath.Join(project.Root, "loom")
	for _, args := range [][]string{
		{"add", "-A"},
		{"-c", "user.name=JSON Test", "-c", "user.email=json@example.com", "commit", "-m", "init"},
		{"push", "-u", "origin", "main"},
	} {
		if _, err := runner.Run(context.Background(), loom, gitx.Opts{}, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	t.Chdir(project.Root)
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "AGENTS.md"), []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	commands := [][]string{
		{"--json", "--version"},
		{"--json", "project", ":status"},
		{"--json", "project", ":doctor"},
		{"--json", "project", ":link"},
		{"--json", "project", ":unlink"},
		{"--json", "project", ":migrate", "--dry-run"},
		{"--json", "repo", ":list"},
		{"--json", "repo", ":fetch"},
		{"--json", "agent", ":list"},
		{"--json", "skill", ":list"},
		{"--json", "knowledge", ":import", "--from", "path", "--dry-run", source},
		{"--json", "config", ":lang"},
	}
	for _, args := range commands {
		name := strings.Join(args, " ")
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(args, env, &stdout, &stderr)
			if stderr.Len() != 0 {
				t.Fatalf("stderr = %q, want empty", stderr.String())
			}
			var envelope map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if envelope["schema"] != float64(1) || envelope["ok"] != true {
				t.Errorf("envelope = %v", envelope)
			}
			if envelope["command"] == "" {
				t.Errorf("empty command in %v", envelope)
			}
			if _, ok := envelope["warnings"]; !ok {
				t.Errorf("missing warnings in %v", envelope)
			}
			if code != 0 {
				t.Errorf("exit = %d, want 0", code)
			}
		})
	}
}

func TestJSONErrorsAndConflicts(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	run := func(args ...string) (map[string]any, int) {
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty", stderr.String())
		}
		var envelope map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
		}
		return envelope, code
	}

	envelope, code := run("--json", "--help")
	if code != 2 || envelope["ok"] != false {
		t.Errorf("--help --json = %v/%d", envelope, code)
	}
	errValue, _ := envelope["error"].(map[string]any)
	if errValue["code"] != failure.CodeCLIFlagConflict {
		t.Errorf("error = %v", errValue)
	}

	envelope, code = run("--json", "repo", ":bogus")
	if code != 2 || envelope["ok"] != false {
		t.Errorf("unknown action = %v/%d", envelope, code)
	}

	envelope, code = run("--json", "project", ":new", "x")
	if code != 1 || envelope["ok"] != false {
		t.Errorf("project :new outside a project = %v/%d", envelope, code)
	}
}

func TestVersionIncludesCommitAndDate(t *testing.T) {
	cfg := t.TempDir()
	env := envFrom(map[string]string{"APPDATA": cfg, "XDG_CONFIG_HOME": cfg, "HOME": cfg})
	oldCommit, oldDate := version.Commit, version.Date
	version.Commit, version.Date = "abc1234", "2026-12-01"
	t.Cleanup(func() { version.Commit, version.Date = oldCommit, oldDate })

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--version"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	want := fmt.Sprintf("trama %s (abc1234, 2026-12-01) %s/%s\n", version.Version, runtime.GOOS, runtime.GOARCH)
	if stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("--version = %q/%q, want %q", stdout.String(), stderr.String(), want)
	}
}
