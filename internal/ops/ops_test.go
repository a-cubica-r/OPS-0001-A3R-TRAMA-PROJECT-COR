package ops_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

func requireFailure(t *testing.T, err error, code, key string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code {
		t.Errorf("code = %q, want %q", ferr.Code, code)
	}
	if ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
}

func newRunner(t *testing.T) gitx.Runner {
	t.Helper()

	r, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	return r
}

func TestNewProjectStructure(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()

	result, err := ops.NewProject(r, ops.ProjectNewOptions{
		Name:    "demo",
		Dir:     base,
		Version: "0.0.0-test",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}

	wantRoot := filepath.Join(base, "demo")
	if result.Root != wantRoot {
		t.Errorf("Root = %q, want %q", result.Root, wantRoot)
	}
	if result.Loom != filepath.Join(wantRoot, "loom") {
		t.Errorf("Loom = %q", result.Loom)
	}
	if result.RemoteConfigured {
		t.Error("RemoteConfigured = true without --loom-remote")
	}

	files := []string{
		".trama/state.json",
		"loom/loom.json",
		"loom/.gitignore",
		"loom/skills/.gitkeep",
		"loom/documents/.gitkeep",
		"loom/tools/.gitkeep",
		"loom/knowledge/main/context/.gitkeep",
		"loom/knowledge/main/context/imported/.gitkeep",
		"loom/knowledge/main/commands/.gitkeep",
		"loom/knowledge/main/agents/.gitkeep",
		"loom/knowledge/main/mcp/.gitkeep",
		"loom/knowledge/main/templates/.gitkeep",
		"loom/knowledge/main/adapters/claude/.gitkeep",
		"loom/knowledge/main/adapters/opencode/.gitkeep",
		"loom/knowledge/main/knowledge.json",
		"loom/knowledge/main/AGENTS.md",
	}
	for _, rel := range files {
		info, err := os.Stat(filepath.Join(wantRoot, rel))
		if err != nil {
			t.Errorf("missing %s: %v", rel, err)
			continue
		}
		if info.IsDir() {
			t.Errorf("%s is a directory", rel)
		}
	}

	dirs := []string{
		".trama/backup",
		"repos",
		"loom/.git",
		"loom/documents",
		"loom/tools",
		"loom/knowledge/main/context",
		"loom/knowledge/main/context/imported",
		"loom/knowledge/main/commands",
		"loom/knowledge/main/agents",
		"loom/knowledge/main/mcp",
		"loom/knowledge/main/templates",
		"loom/knowledge/main/adapters/claude",
		"loom/knowledge/main/adapters/opencode",
	}
	for _, rel := range dirs {
		info, err := os.Stat(filepath.Join(wantRoot, rel))
		if err != nil {
			t.Errorf("missing dir %s: %v", rel, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%s is not a directory", rel)
		}
	}

	ctx := context.Background()
	if _, err := r.Run(ctx, result.Loom, gitx.Opts{}, "add", "-A"); err != nil {
		t.Fatalf("git add -A: %v", err)
	}
	res, err := r.Run(ctx, result.Loom, gitx.Opts{}, "ls-files")
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, keep := range []string{
		"skills/.gitkeep",
		"documents/.gitkeep",
		"tools/.gitkeep",
		"knowledge/main/context/.gitkeep",
		"knowledge/main/context/imported/.gitkeep",
		"knowledge/main/commands/.gitkeep",
		"knowledge/main/agents/.gitkeep",
		"knowledge/main/mcp/.gitkeep",
		"knowledge/main/templates/.gitkeep",
		"knowledge/main/adapters/claude/.gitkeep",
		"knowledge/main/adapters/opencode/.gitkeep",
	} {
		if !strings.Contains(res.Stdout, keep) {
			t.Errorf("%s is not tracked by git", keep)
		}
	}

	if _, err := os.Stat(filepath.Join(wantRoot, ".git")); !os.IsNotExist(err) {
		t.Error("the project root is a git repository")
	}

	var manifest format.Manifest
	if err := store.ReadJSON(filepath.Join(result.Loom, "loom.json"), &manifest); err != nil {
		t.Fatalf("loom.json: %v", err)
	}
	if err := manifest.Validate(); err != nil {
		t.Errorf("loom.json does not validate: %v", err)
	}
	if manifest.Name != "demo" {
		t.Errorf("manifest name = %q", manifest.Name)
	}

	var knowledge format.Knowledge
	if err := store.ReadJSON(filepath.Join(result.Loom, "knowledge", "main", "knowledge.json"), &knowledge); err != nil {
		t.Fatalf("knowledge.json: %v", err)
	}
	if err := knowledge.Validate(); err != nil {
		t.Errorf("knowledge.json does not validate: %v", err)
	}
	if len(knowledge.Skills) != 1 || knowledge.Skills[0] != "*" {
		t.Errorf("knowledge skills = %v, want [*]", knowledge.Skills)
	}
	if strings.Join(knowledge.Agents, ",") != "claude,opencode" {
		t.Errorf("knowledge agents = %v", knowledge.Agents)
	}

	var state format.State
	if err := store.ReadJSON(filepath.Join(wantRoot, ".trama", "state.json"), &state); err != nil {
		t.Fatalf("state.json: %v", err)
	}
	if err := state.Validate(); err != nil {
		t.Errorf("state.json does not validate: %v", err)
	}
	if state.CreatedWith != "0.0.0-test" {
		t.Errorf("createdWith = %q", state.CreatedWith)
	}

	gitignore, err := os.ReadFile(filepath.Join(result.Loom, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gitignore), ".env") || !strings.Contains(string(gitignore), ".DS_Store") {
		t.Errorf("base .gitignore = %q", gitignore)
	}

	agents, err := os.ReadFile(filepath.Join(result.Loom, "knowledge", "main", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(agents)) == "" {
		t.Error("AGENTS.md is empty")
	}
}

func TestNewProjectNonEmpty(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()
	root := filepath.Join(base, "demo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := ops.NewProject(r, ops.ProjectNewOptions{Name: "demo", Dir: base})
	requireFailure(t, err, failure.CodeProjectDirNotEmpty, "error.project.dir_not_empty")

	if _, err := os.Stat(filepath.Join(root, "keep.txt")); err != nil {
		t.Errorf("user file was touched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "loom")); !os.IsNotExist(err) {
		t.Error("a partial loom was created")
	}
}

func TestNewProjectUnsafeName(t *testing.T) {
	t.Parallel()
	names := []string{"..", "a/b", "CON", "a ", `a\b`, "."}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			r := newRunner(t)
			base := t.TempDir()

			_, err := ops.NewProject(r, ops.ProjectNewOptions{Name: name, Dir: base})
			requireFailure(t, err, failure.CodeProjectInvalidName, "error.project.invalid_name")

			entries, err := os.ReadDir(base)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("unsafe name created %v", entries)
			}
		})
	}
}

func TestNewProjectLoomRemoteInvalid(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()

	_, err := ops.NewProject(r, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "http://github.com/x/loom",
	})
	requireFailure(t, err, failure.CodeURLScheme, "error.url.scheme")

	if _, err := os.Stat(filepath.Join(base, "demo")); !os.IsNotExist(err) {
		t.Error("a project was created with an invalid remote")
	}
}

func TestNewProjectLoomRemote(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()

	result, err := ops.NewProject(r, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        base,
		LoomRemote: "https://github.com/x/loom",
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	if !result.RemoteConfigured {
		t.Error("RemoteConfigured = false")
	}

	res, err := r.Run(context.Background(), result.Loom, gitx.Opts{}, "remote", "get-url", "origin")
	if err != nil {
		t.Fatalf("remote get-url: %v", err)
	}
	if got := strings.TrimSpace(res.Stdout); got != "https://github.com/x/loom" {
		t.Errorf("origin = %q", got)
	}

	res, err = r.Run(context.Background(), result.Loom, gitx.Opts{}, "for-each-ref")
	if err != nil {
		t.Fatalf("for-each-ref: %v", err)
	}
	if got := strings.TrimSpace(res.Stdout); got != "" {
		t.Errorf("loom refs = %q, want none (no commit or push)", got)
	}
}

func TestNewProjectExistingEmptyDir(t *testing.T) {
	t.Parallel()
	r := newRunner(t)
	base := t.TempDir()
	root := filepath.Join(base, "demo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := ops.NewProject(r, ops.ProjectNewOptions{Name: "demo", Dir: base})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	if result.Root != root {
		t.Errorf("Root = %q, want %q", result.Root, root)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "loom.json")); err != nil {
		t.Errorf("loom.json missing: %v", err)
	}
}
