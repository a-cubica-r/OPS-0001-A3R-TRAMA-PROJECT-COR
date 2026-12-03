package guard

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

func newRepo(t *testing.T, r gitx.Runner) string {
	t.Helper()

	dir := t.TempDir()
	runGit(t, r, dir, "init", "-b", "main")
	runGit(t, r, dir, "config", "user.name", "Trama Test")
	runGit(t, r, dir, "config", "user.email", "trama@example.com")
	runGit(t, r, dir, "config", "commit.gpgsign", "false")
	writeFile(t, dir, "a.txt", "base\n")
	runGit(t, r, dir, "add", "a.txt")
	runGit(t, r, dir, "commit", "-m", "base")
	return dir
}

func newRemote(t *testing.T, r gitx.Runner) (work, bare string) {
	t.Helper()

	bare = filepath.Join(t.TempDir(), "remote.git")
	runGit(t, r, "", "init", "--bare", bare)

	work = filepath.Join(t.TempDir(), "work")
	runGit(t, r, "", "init", "-b", "main", work)
	runGit(t, r, work, "config", "user.name", "Trama Test")
	runGit(t, r, work, "config", "user.email", "trama@example.com")
	runGit(t, r, work, "config", "commit.gpgsign", "false")
	writeFile(t, work, "a.txt", "base\n")
	runGit(t, r, work, "add", "a.txt")
	runGit(t, r, work, "commit", "-m", "base")
	runGit(t, r, work, "remote", "add", "origin", bare)
	runGit(t, r, work, "push", "-u", "origin", "main")
	return work, bare
}

func runGit(t *testing.T, r gitx.Runner, dir string, args ...string) string {
	t.Helper()

	res, err := r.Run(context.Background(), dir, gitx.Opts{}, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

func runGitFail(t *testing.T, r gitx.Runner, dir string, args ...string) {
	t.Helper()
	_, _ = r.Run(context.Background(), dir, gitx.Opts{}, args...)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func validPointer(loom string) format.Pointer {
	return format.Pointer{Format: 1, Loom: loom}
}

func TestWritePointerCommitKeepsUserChanges(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	writeFile(t, dir, "a.txt", "user unstaged\n")
	writeFile(t, dir, "b.txt", "user staged\n")
	runGit(t, r, dir, "add", "b.txt")
	writeFile(t, dir, "b.txt", "user staged then modified\n")

	beforeHash, err := TreeHash(dir)
	if err != nil {
		t.Fatalf("TreeHash: %v", err)
	}
	beforeCached := runGit(t, r, dir, "diff", "--cached")

	changed, needsCommit, err := g.WritePointer(validPointer("https://github.com/x/loom"))
	if err != nil {
		t.Fatalf("WritePointer: %v", err)
	}
	if !changed || !needsCommit {
		t.Fatalf("WritePointer = %t, %t; want true, true", changed, needsCommit)
	}
	if err := g.CommitPointer(SubjectAdd); err != nil {
		t.Fatalf("CommitPointer: %v", err)
	}

	afterHash, err := TreeHash(dir)
	if err != nil {
		t.Fatalf("TreeHash: %v", err)
	}
	afterCached := runGit(t, r, dir, "diff", "--cached")
	if afterHash != beforeHash {
		t.Errorf("TreeHash changed: %s -> %s", beforeHash, afterHash)
	}
	if afterCached != beforeCached {
		t.Errorf("staged user changes changed:\nbefore:\n%s\nafter:\n%s", beforeCached, afterCached)
	}

	body := runGit(t, r, dir, "log", "-1", "--format=%B")
	if !strings.Contains(body, SubjectAdd) || !strings.Contains(body, "Trama-Generated: true") {
		t.Errorf("commit body = %q", body)
	}

	path := filepath.Join(dir, pointerFile)
	var p format.Pointer
	if err := store.ReadJSON(path, &p); err != nil {
		t.Fatalf("ReadJSON pointer: %v", err)
	}
	if err := p.Validate(); err != nil {
		t.Errorf("pointer does not validate: %v", err)
	}
	if p.Loom != "https://github.com/x/loom" {
		t.Errorf("loom = %q", p.Loom)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\n  \"format\": 1") || !strings.HasSuffix(string(raw), "\n") {
		t.Errorf("pointer is not plan-formatted: %q", raw)
	}

	status := runGit(t, r, dir, "status", "--porcelain")
	if strings.Contains(status, pointerFile) {
		t.Errorf("pointer is still dirty: %s", status)
	}
}

func TestWritePointerSameLoom(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	changed, needsCommit, err := g.WritePointer(validPointer("https://github.com/x/loom"))
	if err != nil || !changed || !needsCommit {
		t.Fatalf("WritePointer = %t, %t, %v", changed, needsCommit, err)
	}
	if err := g.CommitPointer(SubjectAdd); err != nil {
		t.Fatal(err)
	}
	count := runGit(t, r, dir, "rev-list", "--count", "HEAD")

	changed, needsCommit, err = g.WritePointer(validPointer("git@github.com:x/loom"))
	if err != nil {
		t.Fatalf("WritePointer same loom: %v", err)
	}
	if changed {
		t.Error("WritePointer changed = true for the same loom")
	}
	if needsCommit {
		t.Error("needsCommit = true for a committed same loom")
	}
	if got := runGit(t, r, dir, "rev-list", "--count", "HEAD"); got != count {
		t.Errorf("commit count changed: %s -> %s", count, got)
	}
}

func TestWritePointerForeign(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom-a")); err != nil {
		t.Fatal(err)
	}
	if err := g.CommitPointer(SubjectAdd); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, pointerFile)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	count := runGit(t, r, dir, "rev-list", "--count", "HEAD")

	_, _, err = g.WritePointer(validPointer("https://github.com/x/loom-b"))
	requireFailure(t, err, failure.CodePointerForeign, "error.pointer.foreign")

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("foreign pointer was modified")
	}
	if got := runGit(t, r, dir, "rev-list", "--count", "HEAD"); got != count {
		t.Errorf("commit count changed: %s -> %s", count, got)
	}
}

func TestWritePointerNotOurs(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"unknown field", `{"format":1,"extra":true}`},
		{"not json", `not json`},
		{"invalid loom", `{"format":1,"loom":"http://github.com/x/loom"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRunner(t)
			dir := newRepo(t, r)
			g := New(r, dir)
			path := filepath.Join(dir, pointerFile)
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}

			_, _, err := g.WritePointer(validPointer("https://github.com/x/loom"))
			requireFailure(t, err, failure.CodePointerNotOurs, "error.pointer.not_ours")

			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != tc.content {
				t.Errorf("pointer was modified: %q", after)
			}
		})
	}
}

func TestWritePointerInvalid(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	_, _, err := g.WritePointer(validPointer("http://github.com/x/loom"))
	requireFailure(t, err, failure.CodeURLScheme, "error.url.scheme")

	if _, err := os.Stat(filepath.Join(dir, pointerFile)); !os.IsNotExist(err) {
		t.Error("invalid pointer was written")
	}
}

func TestWritePointerBusy(t *testing.T) {
	cases := []struct {
		name  string
		state gitx.RepoState
		setup func(t *testing.T, r gitx.Runner, dir string)
	}{
		{"merge", gitx.Merge, setupMerge},
		{"rebase", gitx.Rebase, setupRebase},
		{"cherry-pick", gitx.CherryPick, setupCherryPick},
		{"revert", gitx.Revert, setupRevert},
		{"bisect", gitx.Bisect, setupBisect},
		{"detached", gitx.Detached, setupDetached},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRunner(t)
			dir := newRepo(t, r)
			tc.setup(t, r, dir)
			g := New(r, dir)

			_, _, err := g.WritePointer(validPointer("https://github.com/x/loom"))
			requireFailure(t, err, failure.CodeRepoBusy, "error.repo.busy")

			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal("not a failure error")
			}
			if ferr.Params["state"] != string(tc.state) {
				t.Errorf("state = %q, want %q", ferr.Params["state"], tc.state)
			}
			if _, err := os.Stat(filepath.Join(dir, pointerFile)); !os.IsNotExist(err) {
				t.Error("pointer was written in a busy repo")
			}
		})
	}
}

func TestWritePointerMissingIdentity(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)

	runGit(t, r, dir, "config", "--unset", "user.name")
	runGit(t, r, dir, "config", "--unset", "user.email")

	empty := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	g := New(r, dir)
	_, _, err := g.WritePointer(validPointer("https://github.com/x/loom"))
	requireFailure(t, err, failure.CodeGitIdentity, "error.git.identity")

	if _, err := os.Stat(filepath.Join(dir, pointerFile)); !os.IsNotExist(err) {
		t.Error("pointer was written without identity")
	}
}

func TestCommitPointerHookFailure(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	hook := filepath.Join(dir, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho \"lint failed\" >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	changed, needsCommit, err := g.WritePointer(validPointer("https://github.com/x/loom"))
	if err != nil || !changed || !needsCommit {
		t.Fatalf("WritePointer = %t, %t, %v", changed, needsCommit, err)
	}

	err = g.CommitPointer(SubjectAdd)
	requireFailure(t, err, failure.CodeGitHookFailed, "error.git.hook_failed")
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatal("not a failure error")
	}
	if !strings.Contains(ferr.Params["stderr"], "lint failed") {
		t.Errorf("stderr = %q", ferr.Params["stderr"])
	}

	if _, err := os.Stat(filepath.Join(dir, pointerFile)); err != nil {
		t.Fatalf("pointer was removed after a hook failure: %v", err)
	}
	if got := runGit(t, r, dir, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("commit count = %s, want 1", got)
	}

	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}

	changed, needsCommit, err = g.WritePointer(validPointer("https://github.com/x/loom"))
	if err != nil {
		t.Fatalf("WritePointer retry: %v", err)
	}
	if changed {
		t.Error("changed = true on retry, want false")
	}
	if !needsCommit {
		t.Error("needsCommit = false on retry, want true")
	}
	if err := g.CommitPointer(SubjectAdd); err != nil {
		t.Fatalf("CommitPointer retry: %v", err)
	}
	if got := runGit(t, r, dir, "rev-list", "--count", "HEAD"); got != "2" {
		t.Errorf("commit count = %s, want 2", got)
	}
}

func TestCommitPointerHooksPath(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	hooks := filepath.Join(dir, "ci-hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(hooks, "commit-msg")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho \"policy failed\" >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, r, dir, "config", "core.hooksPath", "ci-hooks")

	if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom")); err != nil {
		t.Fatal(err)
	}
	requireFailure(t, g.CommitPointer(SubjectAdd), failure.CodeGitHookFailed, "error.git.hook_failed")
}

func TestCommitPointerNothingToCommit(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom")); err != nil {
		t.Fatal(err)
	}
	if err := g.CommitPointer(SubjectAdd); err != nil {
		t.Fatal(err)
	}

	requireFailure(t, g.CommitPointer(SubjectAdd), failure.CodeGitFailed, "error.git.failed")
}

func TestRemovePointer(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)
	g := New(r, dir)

	if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom")); err != nil {
		t.Fatal(err)
	}
	if err := g.CommitPointer(SubjectAdd); err != nil {
		t.Fatal(err)
	}

	_, err := g.RemovePointer("https://github.com/x/other")
	requireFailure(t, err, failure.CodePointerForeign, "error.pointer.foreign")
	if _, err := os.Stat(filepath.Join(dir, pointerFile)); err != nil {
		t.Fatalf("foreign removal touched the pointer: %v", err)
	}

	changed, err := g.RemovePointer("https://github.com/x/loom")
	if err != nil {
		t.Fatalf("RemovePointer: %v", err)
	}
	if !changed {
		t.Error("RemovePointer changed = false")
	}
	if _, err := os.Stat(filepath.Join(dir, pointerFile)); !os.IsNotExist(err) {
		t.Error("pointer still exists")
	}
	body := runGit(t, r, dir, "log", "-1", "--format=%B")
	if !strings.Contains(body, SubjectRemove) || !strings.Contains(body, "Trama-Generated: true") {
		t.Errorf("removal commit body = %q", body)
	}
	changed, err = g.RemovePointer("https://github.com/x/loom")
	if err != nil || changed {
		t.Errorf("second RemovePointer = %t, %v", changed, err)
	}
}

func TestRemovePointerUncommitted(t *testing.T) {
	t.Run("untracked", func(t *testing.T) {
		r := newRunner(t)
		dir := newRepo(t, r)
		g := New(r, dir)

		if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom")); err != nil {
			t.Fatal(err)
		}

		changed, err := g.RemovePointer("https://github.com/x/loom")
		if err != nil || !changed {
			t.Fatalf("RemovePointer = %t, %v", changed, err)
		}
		if _, err := os.Stat(filepath.Join(dir, pointerFile)); !os.IsNotExist(err) {
			t.Error("pointer still exists")
		}
		if got := runGit(t, r, dir, "rev-list", "--count", "HEAD"); got != "1" {
			t.Errorf("commit count = %s, want 1", got)
		}
		if status := runGit(t, r, dir, "status", "--porcelain"); status != "" {
			t.Errorf("status = %q, want clean", status)
		}
	})

	t.Run("staged", func(t *testing.T) {
		r := newRunner(t)
		dir := newRepo(t, r)
		g := New(r, dir)

		if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom")); err != nil {
			t.Fatal(err)
		}
		runGit(t, r, dir, "add", "--", pointerFile)

		changed, err := g.RemovePointer("https://github.com/x/loom")
		if err != nil || !changed {
			t.Fatalf("RemovePointer = %t, %v", changed, err)
		}
		if _, err := os.Stat(filepath.Join(dir, pointerFile)); !os.IsNotExist(err) {
			t.Error("pointer still exists")
		}
		if got := runGit(t, r, dir, "rev-list", "--count", "HEAD"); got != "1" {
			t.Errorf("commit count = %s, want 1", got)
		}
		if status := runGit(t, r, dir, "status", "--porcelain"); status != "" {
			t.Errorf("status = %q, want clean", status)
		}
	})
}

func TestPushIfLocked(t *testing.T) {
	t.Run("no upstream", func(t *testing.T) {
		r := newRunner(t)
		dir := newRepo(t, r)
		g := New(r, dir)

		pushed, reason, err := g.PushIfLocked()
		if err != nil || pushed || reason != ReasonNoUpstream {
			t.Errorf("PushIfLocked = %t, %q, %v; want false, %q, nil", pushed, reason, err, ReasonNoUpstream)
		}
	})

	t.Run("foreign commits", func(t *testing.T) {
		r := newRunner(t)
		work, _ := newRemote(t, r)
		g := New(r, work)

		writeFile(t, work, "a.txt", "user\n")
		runGit(t, r, work, "commit", "-am", "user without trailer")

		pushed, reason, err := g.PushIfLocked()
		if err != nil || pushed || reason != ReasonForeignCommits {
			t.Errorf("PushIfLocked = %t, %q, %v; want false, %q, nil", pushed, reason, err, ReasonForeignCommits)
		}
	})

	t.Run("all trama", func(t *testing.T) {
		r := newRunner(t)
		work, bare := newRemote(t, r)
		g := New(r, work)

		if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom")); err != nil {
			t.Fatal(err)
		}
		if err := g.CommitPointer(SubjectAdd); err != nil {
			t.Fatal(err)
		}

		pushed, reason, err := g.PushIfLocked()
		if err != nil || !pushed || reason != "" {
			t.Fatalf("PushIfLocked = %t, %q, %v", pushed, reason, err)
		}

		if got := runGit(t, r, bare, "log", "-1", "--format=%s", "main"); got != SubjectAdd {
			t.Errorf("remote head = %q, want %q", got, SubjectAdd)
		}
	})
}

func TestPushIfLockedMatching(t *testing.T) {
	r := newRunner(t)
	work, bare := newRemote(t, r)
	g := New(r, work)

	runGit(t, r, work, "config", "push.default", "matching")
	runGit(t, r, work, "checkout", "-b", "feat")
	writeFile(t, work, "a.txt", "feat user\n")
	runGit(t, r, work, "commit", "-am", "user commit on feat")
	runGit(t, r, work, "checkout", "main")

	if _, _, err := g.WritePointer(validPointer("https://github.com/x/loom")); err != nil {
		t.Fatal(err)
	}
	if err := g.CommitPointer(SubjectAdd); err != nil {
		t.Fatal(err)
	}

	pushed, reason, err := g.PushIfLocked()
	if err != nil || !pushed || reason != "" {
		t.Fatalf("PushIfLocked = %t, %q, %v", pushed, reason, err)
	}

	if got := runGit(t, r, bare, "log", "-1", "--format=%s", "main"); got != SubjectAdd {
		t.Errorf("remote main = %q, want %q", got, SubjectAdd)
	}
	if _, err := r.Run(context.Background(), bare, gitx.Opts{}, "show-ref", "--verify", "--quiet", "refs/heads/feat"); err == nil {
		t.Error("feat was pushed by push.default=matching")
	}
}

func TestGuardSymlink(t *testing.T) {
	t.Run("pointer path", func(t *testing.T) {
		r := newRunner(t)
		dir := newRepo(t, r)
		g := New(r, dir)

		target := filepath.Join(t.TempDir(), "target")
		if err := os.WriteFile(target, []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, pointerFile)); err != nil {
			t.Skipf("symlink not permitted: %v", err)
		}

		_, _, err := g.WritePointer(validPointer("https://github.com/x/loom"))
		requireFailure(t, err, failure.CodeGuardPath, "error.guard.path")

		after, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != "keep\n" {
			t.Errorf("symlink target changed: %q", after)
		}
	})

	t.Run("repository path", func(t *testing.T) {
		r := newRunner(t)
		real := newRepo(t, r)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(real, link); err != nil {
			t.Skipf("symlink not permitted: %v", err)
		}

		g := New(r, link)
		_, _, err := g.WritePointer(validPointer("https://github.com/x/loom"))
		requireFailure(t, err, failure.CodeGuardPath, "error.guard.path")
	})
}

func TestTreeHash(t *testing.T) {
	r := newRunner(t)
	dir := newRepo(t, r)

	before, err := TreeHash(dir)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, pointerFile)
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	afterPointer, err := TreeHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	if afterPointer != before {
		t.Error("the pointer changed the tree hash")
	}

	writeFile(t, dir, "user.txt", "user\n")
	afterUser, err := TreeHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	if afterUser == before {
		t.Error("a user file did not change the tree hash")
	}
}

func setupMerge(t *testing.T, r gitx.Runner, dir string) {
	runGit(t, r, dir, "checkout", "-b", "other")
	writeFile(t, dir, "a.txt", "other\n")
	runGit(t, r, dir, "commit", "-am", "other")
	runGit(t, r, dir, "checkout", "main")
	writeFile(t, dir, "a.txt", "main\n")
	runGit(t, r, dir, "commit", "-am", "main")
	runGitFail(t, r, dir, "merge", "other")
}

func setupRebase(t *testing.T, r gitx.Runner, dir string) {
	runGit(t, r, dir, "checkout", "-b", "topic")
	writeFile(t, dir, "a.txt", "topic\n")
	runGit(t, r, dir, "commit", "-am", "topic")
	runGit(t, r, dir, "checkout", "main")
	writeFile(t, dir, "a.txt", "main\n")
	runGit(t, r, dir, "commit", "-am", "main")
	runGit(t, r, dir, "checkout", "topic")
	runGitFail(t, r, dir, "rebase", "main")
}

func setupCherryPick(t *testing.T, r gitx.Runner, dir string) {
	runGit(t, r, dir, "checkout", "-b", "other")
	writeFile(t, dir, "a.txt", "other\n")
	runGit(t, r, dir, "commit", "-am", "other")
	sha := runGit(t, r, dir, "rev-parse", "HEAD")
	runGit(t, r, dir, "checkout", "main")
	writeFile(t, dir, "a.txt", "main\n")
	runGit(t, r, dir, "commit", "-am", "main")
	runGitFail(t, r, dir, "cherry-pick", sha)
}

func setupRevert(t *testing.T, r gitx.Runner, dir string) {
	writeFile(t, dir, "a.txt", "one\n")
	runGit(t, r, dir, "commit", "-am", "one")
	sha := runGit(t, r, dir, "rev-parse", "HEAD")
	writeFile(t, dir, "a.txt", "two\n")
	runGit(t, r, dir, "commit", "-am", "two")
	runGitFail(t, r, dir, "revert", "--no-edit", sha)
}

func setupBisect(t *testing.T, r gitx.Runner, dir string) {
	writeFile(t, dir, "a.txt", "two\n")
	runGit(t, r, dir, "commit", "-am", "two")
	good := runGit(t, r, dir, "rev-parse", "HEAD~1")
	runGit(t, r, dir, "bisect", "start")
	runGit(t, r, dir, "bisect", "bad", "HEAD")
	runGit(t, r, dir, "bisect", "good", good)
}

func setupDetached(t *testing.T, r gitx.Runner, dir string) {
	head := runGit(t, r, dir, "rev-parse", "HEAD")
	runGit(t, r, dir, "checkout", "--detach", head)
}
