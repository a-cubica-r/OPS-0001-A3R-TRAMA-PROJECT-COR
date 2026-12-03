package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

// newEmptyBare creates a bare repository with no commits by copying the fixture.
func newEmptyBare(t *testing.T, r gitx.Runner) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "loom.git")
	copyTree(t, templateEmptyBare, bare)
	return bare
}

// newLoomProject creates a project whose loom origin is bare.
func newLoomProject(t *testing.T, r gitx.Runner, bare string) string {
	t.Helper()
	result, err := ops.NewProject(r, ops.ProjectNewOptions{
		Name:       "demo",
		Dir:        t.TempDir(),
		LoomRemote: fileURL(bare),
		URLPolicy:  allowFile,
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	return result.Root
}

func pushLoom(t *testing.T, r gitx.Runner, root string, opts ops.LoomPushOptions) (ops.LoomPushResult, error) {
	t.Helper()
	opts.Root = root
	return ops.PushLoom(r, opts)
}

func TestPushLoomCommitsAndPushes(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	write(t, filepath.Join(root, "loom"), "knowledge/main/AGENTS.md", "shared\n")

	result, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	if !result.Committed || !result.Pushed || result.UpToDate {
		t.Fatalf("result = %+v", result)
	}
	if result.Subject != ops.LoomCommitSubject || result.Branch != "main" {
		t.Errorf("subject/branch = %q/%q", result.Subject, result.Branch)
	}
	if len(result.Changes) == 0 {
		t.Error("changes were not reported")
	}

	clone := filepath.Join(t.TempDir(), "clone")
	run(t, r, "", "clone", "--", bare, clone)
	body := run(t, r, clone, "log", "-1", "--format=%B")
	if !strings.Contains(body, ops.LoomCommitSubject) || !strings.Contains(body, "Trama-Generated: true") {
		t.Errorf("commit body = %q", body)
	}
}

func TestPushLoomCustomMessage(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	write(t, filepath.Join(root, "loom"), "documents/note.md", "note\n")

	result, err := pushLoom(t, r, root, ops.LoomPushOptions{Message: "docs: add note"})
	if err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	if result.Subject != "docs: add note" {
		t.Errorf("subject = %q", result.Subject)
	}

	clone := filepath.Join(t.TempDir(), "clone")
	run(t, r, "", "clone", "--", bare, clone)
	subject := run(t, r, clone, "log", "-1", "--format=%s")
	if subject != "docs: add note" {
		t.Errorf("remote subject = %q", subject)
	}
}

func TestPushLoomUpToDate(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("first PushLoom: %v", err)
	}

	result, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if err != nil {
		t.Fatalf("second PushLoom: %v", err)
	}
	if !result.UpToDate || result.Committed || result.Pushed {
		t.Fatalf("result = %+v", result)
	}
}

func TestPushLoomPushesPendingCommit(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("first PushLoom: %v", err)
	}

	loom := filepath.Join(root, "loom")
	write(t, loom, "documents/pending.md", "pending\n")
	run(t, r, loom, "add", "-A")
	run(t, r, loom, "commit", "-m", "docs: pending", "-m", ops.LoomGeneratedTrailer)

	result, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	if result.Committed || !result.Pushed || result.UpToDate {
		t.Fatalf("result = %+v", result)
	}
}

func TestPushLoomBehind(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("first PushLoom: %v", err)
	}

	other := filepath.Join(t.TempDir(), "other")
	run(t, r, "", "clone", "--", bare, other)
	write(t, other, "documents/remote.md", "remote\n")
	run(t, r, other, "add", "-A")
	run(t, r, other, "commit", "-m", "docs: remote", "-m", ops.LoomGeneratedTrailer)
	run(t, r, other, "push", "origin", "main")

	write(t, filepath.Join(root, "loom"), "documents/local.md", "local\n")
	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	requireFailure(t, err, failure.CodeLoomBehind, "error.loom.behind")
}

func TestPushLoomWithoutRemote(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	requireFailure(t, err, failure.CodeLoomNoRemote, "error.loom.no_remote")
}

func TestPushLoomWithoutIdentity(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, false)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	write(t, filepath.Join(root, "loom"), "documents/note.md", "note\n")

	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	requireFailure(t, err, failure.CodeGitIdentity, "error.git.identity")
}

func TestPushLoomSecretSuspect(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	write(t, filepath.Join(root, "loom"), "documents/credentials.json", "{}\n")

	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	requireFailure(t, err, failure.CodeLoomSecretSuspect, "error.loom.secret_suspect")

	loom := filepath.Join(root, "loom")
	if out := run(t, r, loom, "status", "--porcelain", "--untracked-files=all"); !strings.Contains(out, "credentials.json") {
		t.Errorf("secret was staged or committed: %q", out)
	}
	if _, err := os.Stat(filepath.Join(loom, ".git", "refs", "heads", "main")); err == nil {
		t.Error("a commit was created despite the secret")
	}
}
