package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func TestImportCleanupRemovesOnlyTrackedIdentical(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{
		"AGENTS.md":             "# repo\n",
		"CLAUDE.md":             "# claude\n",
		".claude/commands/x.md": "---\nname: x\ndescription: X\n---\n",
	})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(root, "repos", "api")
	write(t, clone, "CLAUDE.md", "# modified\n")
	write(t, clone, "untracked.txt", "keep\n")

	result := applyImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "yes"})
	if !result.CleanupCommit {
		t.Fatalf("cleanup did not commit: %+v", result)
	}
	for _, rel := range []string{"AGENTS.md", ".claude/commands/x.md"} {
		if _, err := os.Stat(filepath.Join(clone, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s was not removed", rel)
		}
	}
	for _, rel := range []string{"CLAUDE.md", "untracked.txt"} {
		if _, err := os.Stat(filepath.Join(clone, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s was removed but must stay: %v", rel, err)
		}
	}
	if got := run(t, r, clone, "log", "-1", "--format=%s"); got != guard.SubjectImport {
		t.Errorf("commit subject = %q, want %q", got, guard.SubjectImport)
	}
	if got := run(t, r, api, "log", "-1", "--format=%s", "main"); got != guard.SubjectImport {
		t.Errorf("pushed subject = %q, want %q", got, guard.SubjectImport)
	}
}

func TestImportCleanupAskWithoutTerminalSkips(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{"AGENTS.md": "# repo\n"})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	result := applyImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "ask"})
	if result.CleanupCommit {
		t.Error("cleanup committed without terminal")
	}
	var skipped bool
	for _, warning := range result.Warnings {
		if warning.Code == ops.WImportCleanupSkipped {
			skipped = true
		}
	}
	if !skipped {
		t.Errorf("warnings = %+v, want W_IMPORT_CLEANUP_SKIPPED", result.Warnings)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", "AGENTS.md")); err != nil {
		t.Errorf("AGENTS.md was removed: %v", err)
	}
}

func TestImportCleanupAskWithConfirmer(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{"AGENTS.md": "# repo\n"})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	called := false
	result := applyImport(t, r, root, ops.ImportOptions{
		Source: "api", From: "repo", Clean: "ask", Interactive: true,
		Confirm: func(paths []string) (bool, error) {
			called = true
			if len(paths) != 1 || paths[0] != "AGENTS.md" {
				t.Errorf("paths = %v", paths)
			}
			return true, nil
		},
	})
	if !called || !result.CleanupCommit {
		t.Errorf("called/commit = %t/%t", called, result.CleanupCommit)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", "AGENTS.md")); !os.IsNotExist(err) {
		t.Error("AGENTS.md was kept after a yes")
	}
}

func TestImportCleanupBusyRepo(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{"AGENTS.md": "# repo\n"})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(root, "repos", "api")
	write(t, filepath.Join(clone, ".git"), "MERGE_HEAD", "deadbeef\n")
	_, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", Clean: "yes", URLPolicy: allowFile,
	})
	requireFailure(t, err, "E_REPO_BUSY", "error.repo.busy")
}

func TestImportCleanupSkipsForeignPush(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{"AGENTS.md": "# repo\n"})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(root, "repos", "api")
	write(t, clone, "user.txt", "user\n")
	run(t, r, clone, "add", "user.txt")
	run(t, r, clone, "commit", "-m", "user change")

	result := applyImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "yes"})
	if result.PushWarning != guard.ReasonForeignCommits {
		t.Errorf("push warning = %q, want %q", result.PushWarning, guard.ReasonForeignCommits)
	}
	if got := run(t, r, api, "log", "-1", "--format=%s", "main"); got == guard.SubjectImport {
		t.Error("the cleanup commit was pushed despite foreign commits")
	}
}

func TestImportCleanupLiteralPathspecs(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{
		".claude/commands/a[1].md": "small\n",
		".claude/commands/a1.md":   strings.Repeat("x", (1<<20)+1),
	})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(root, "repos", "api")
	result := applyImport(t, r, root, ops.ImportOptions{Source: "api", From: "repo", Clean: "yes"})
	if !result.CleanupCommit {
		t.Fatalf("cleanup did not commit: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(clone, ".claude", "commands", "a[1].md")); !os.IsNotExist(err) {
		t.Error("the confirmed file was not removed")
	}
	if _, err := os.Stat(filepath.Join(clone, ".claude", "commands", "a1.md")); err != nil {
		t.Errorf("the glob-matching file was removed: %v", err)
	}
}

func TestImportCleanupHookFailureRestores(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newRepoWithFiles(t, r, map[string]string{"AGENTS.md": "# repo\n"})
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(root, "repos", "api")
	before := treeHashOf(t, clone)
	hook := filepath.Join(clone, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := ops.ApplyImport(r, ops.ImportOptions{
		Root: root, Source: "api", From: "repo", Clean: "yes", URLPolicy: allowFile,
	})
	requireFailure(t, err, "E_GIT_HOOK_FAILED", "error.git.hook_failed")
	if got := treeHashOf(t, clone); got != before {
		t.Error("the tree changed after a failed cleanup commit")
	}
	if got := run(t, r, clone, "status", "--porcelain"); got != "" {
		t.Errorf("the index is not clean: %q", got)
	}
	if _, err := os.Stat(filepath.Join(clone, "AGENTS.md")); err != nil {
		t.Errorf("AGENTS.md was not restored: %v", err)
	}
}
