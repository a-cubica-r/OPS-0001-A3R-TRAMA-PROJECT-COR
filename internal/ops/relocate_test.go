package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

const oldLoomURL = "https://github.com/x/old-loom"
const newLoomURL = "https://github.com/x/new-loom"

func pointerLoom(t *testing.T, root, name string) string {
	t.Helper()
	var pointer format.Pointer
	if err := store.ReadJSON(filepath.Join(root, "repos", name, ".trama-loomref.json"), &pointer); err != nil {
		t.Fatal(err)
	}
	return pointer.Loom
}

func relocateFixture(t *testing.T, r gitx.Runner) (root, bare string) {
	t.Helper()
	root = newProject(t, r, oldLoomURL)
	bare = newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{
		Root: root, URL: fileURL(bare), URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	return root, bare
}

func TestRelocateLoomRewritesPointers(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)
	repo := filepath.Join(root, "repos", "api")

	result, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateLoom: %v", err)
	}
	if !result.Changed || len(result.Repos) != 1 || result.Repos[0] != "api" || len(result.Missing) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if got := pointerLoom(t, root, "api"); got != newLoomURL {
		t.Errorf("pointer = %q", got)
	}
	if origin := run(t, r, filepath.Join(root, "loom"), "remote", "get-url", "origin"); origin != newLoomURL {
		t.Errorf("loom origin = %q", origin)
	}
	if subject := run(t, r, repo, "log", "-1", "--format=%s"); subject != guard.SubjectRelocate {
		t.Errorf("commit subject = %q", subject)
	}

	again, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("second RelocateLoom: %v", err)
	}
	if again.Changed || len(again.Repos) != 0 {
		t.Errorf("second result = %+v", again)
	}
}

func TestRelocateLoomDryRun(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)

	result, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, DryRun: true, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateLoom: %v", err)
	}
	if !result.DryRun || len(result.Repos) != 1 || result.Changed {
		t.Errorf("result = %+v", result)
	}
	if got := pointerLoom(t, root, "api"); got != oldLoomURL {
		t.Errorf("pointer changed: %q", got)
	}
	if origin := run(t, r, filepath.Join(root, "loom"), "remote", "get-url", "origin"); origin != oldLoomURL {
		t.Errorf("loom origin changed: %q", origin)
	}
}

func TestRelocateLoomMissingClone(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)
	if err := os.RemoveAll(filepath.Join(root, "repos", "api")); err != nil {
		t.Fatal(err)
	}

	result, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateLoom: %v", err)
	}
	if len(result.Missing) != 1 || result.Missing[0] != "api" {
		t.Errorf("missing = %v", result.Missing)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == ops.WarningRelocateMissingClone && strings.Contains(warning.Params["repos"], "api") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v", result.Warnings)
	}
}

func TestRelocateLoomForeignAndBusy(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)
	repo := filepath.Join(root, "repos", "api")

	if err := store.WriteJSON(filepath.Join(repo, ".trama-loomref.json"),
		format.Pointer{Format: 1, Loom: "https://github.com/x/another"}); err != nil {
		t.Fatal(err)
	}
	_, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{Root: root, URL: newLoomURL, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodePointerForeign, "error.pointer.foreign")

	if err := store.WriteJSON(filepath.Join(repo, ".trama-loomref.json"),
		format.Pointer{Format: 1, Loom: oldLoomURL}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "MERGE_HEAD"), []byte("0000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = ops.RelocateLoom(r, ops.LoomRelocateOptions{Root: root, URL: newLoomURL, URLPolicy: allowFile})
	requireFailure(t, err, failure.CodeRepoBusy, "error.repo.busy")
	if origin := run(t, r, filepath.Join(root, "loom"), "remote", "get-url", "origin"); origin != oldLoomURL {
		t.Errorf("origin changed before the busy check: %q", origin)
	}
}

func TestRelocateLoomPushLockSkipsForeignCommits(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)
	repo := filepath.Join(root, "repos", "api")
	write(t, repo, "user.txt", "user\n")
	run(t, r, repo, "add", "user.txt")
	run(t, r, repo, "commit", "-m", "user change")

	result, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateLoom: %v", err)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == guard.WarningPushSkipped && warning.Reason == guard.ReasonForeignCommits {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want a skipped push", result.Warnings)
	}
	if got := pointerLoom(t, root, "api"); got != newLoomURL {
		t.Errorf("pointer = %q", got)
	}
}

func TestRelocateLoomFromWhenOriginIsNew(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)
	run(t, r, filepath.Join(root, "loom"), "remote", "set-url", "origin", newLoomURL)

	_, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodePointerForeign, "error.pointer.foreign")

	result, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, From: oldLoomURL, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateLoom --from: %v", err)
	}
	if !result.Changed || result.From != oldLoomURL {
		t.Errorf("result = %+v", result)
	}
	if got := pointerLoom(t, root, "api"); got != newLoomURL {
		t.Errorf("pointer = %q", got)
	}
	if state := readState(t, root); state.PendingRelocation != nil {
		t.Errorf("pending mark = %+v", state.PendingRelocation)
	}
}

func TestRelocateLoomResumes(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)
	st := readState(t, root)
	st.PendingRelocation = &format.PendingRelocation{Old: oldLoomURL, New: newLoomURL}
	if err := store.WriteJSON(filepath.Join(root, ".trama", "state.json"), st); err != nil {
		t.Fatal(err)
	}
	run(t, r, filepath.Join(root, "loom"), "remote", "set-url", "origin", newLoomURL)

	result, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if !result.Changed {
		t.Errorf("result = %+v, want changed", result)
	}
	if got := pointerLoom(t, root, "api"); got != newLoomURL {
		t.Errorf("pointer = %q, want %q", got, newLoomURL)
	}
	if state := readState(t, root); state.PendingRelocation != nil {
		t.Errorf("pending mark was not cleared: %+v", state.PendingRelocation)
	}

	st = readState(t, root)
	st.PendingRelocation = &format.PendingRelocation{Old: oldLoomURL, New: newLoomURL}
	if err := store.WriteJSON(filepath.Join(root, ".trama", "state.json"), st); err != nil {
		t.Fatal(err)
	}
	_, err = ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: "https://github.com/x/other-loom", URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoBusy, "error.repo.busy")
}

func TestRelocateLoomWritesMissingPointer(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := relocateFixture(t, r)
	if err := os.Remove(filepath.Join(root, "repos", "api", ".trama-loomref.json")); err != nil {
		t.Fatal(err)
	}
	result, err := ops.RelocateLoom(r, ops.LoomRelocateOptions{
		Root: root, URL: newLoomURL, URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateLoom: %v", err)
	}
	if !result.Changed {
		t.Errorf("result = %+v, want changed", result)
	}
	if got := pointerLoom(t, root, "api"); got != newLoomURL {
		t.Errorf("pointer = %q, want %q", got, newLoomURL)
	}
}

func TestRelocateRepo(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, oldLoomURL)
	oldBare := newBare(t, r, "api")
	newBare := newBare(t, r, "api-new")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(oldBare), URLPolicy: allowFile}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	repo := filepath.Join(root, "repos", "api")
	before, err := guard.TreeHash(repo)
	if err != nil {
		t.Fatal(err)
	}

	result, err := ops.RelocateRepo(r, ops.RepoRelocateOptions{
		Root: root, Name: "api", URL: fileURL(newBare), URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateRepo: %v", err)
	}
	if !result.Changed || !result.Clone || result.NewURL != fileURL(newBare) {
		t.Errorf("result = %+v", result)
	}
	if origin := run(t, r, repo, "remote", "get-url", "origin"); origin != fileURL(newBare) {
		t.Errorf("clone origin = %q", origin)
	}
	if entry := readManifest(t, root).Repos[0]; entry.URL != fileURL(newBare) {
		t.Errorf("manifest = %+v", entry)
	}
	after, err := guard.TreeHash(repo)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Error("relocate touched the working tree")
	}

	_, err = ops.RelocateRepo(r, ops.RepoRelocateOptions{
		Root: root, Name: "api", URL: fileURL(newBare), URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoExists, "error.repo.exists")
}

func TestRelocateRepoDuplicateAndMissingClone(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, oldLoomURL)
	apiBare := newBare(t, r, "api")
	botBare := newBare(t, r, "bot")
	for _, bare := range []string{apiBare, botBare} {
		if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
			t.Fatalf("AddRepo: %v", err)
		}
	}
	_, err := ops.RelocateRepo(r, ops.RepoRelocateOptions{
		Root: root, Name: "bot", URL: fileURL(apiBare), URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoExists, "error.repo.exists")

	if err := os.RemoveAll(filepath.Join(root, "repos", "bot")); err != nil {
		t.Fatal(err)
	}
	extra := newBare(t, r, "bot-new")
	result, err := ops.RelocateRepo(r, ops.RepoRelocateOptions{
		Root: root, Name: "bot", URL: fileURL(extra), URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("RelocateRepo without clone: %v", err)
	}
	if result.Clone || !result.Changed {
		t.Errorf("result = %+v", result)
	}
}
