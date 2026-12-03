package ops_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func setRepoURL(t *testing.T, root, name, url string) {
	t.Helper()
	manifest := readManifest(t, root)
	found := false
	for i := range manifest.Repos {
		if manifest.Repos[i].Name == name {
			manifest.Repos[i].URL = url
			found = true
		}
	}
	if !found {
		t.Fatalf("repo %q not in the manifest", name)
	}
	writeManifest(t, root, manifest)
}

// prepareMissingClone points the manifest at a local bare and removes the clone.
func prepareMissingClone(t *testing.T, r gitx.Runner, root, name string) {
	t.Helper()
	bare := newBare(t, r, name+"-remote")
	setRepoURL(t, root, name, fileURL(bare))
	if err := os.RemoveAll(filepath.Join(root, "repos", name)); err != nil {
		t.Fatal(err)
	}
}

func TestMissingAskYes(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	prepareMissingClone(t, r, root, "api")

	var asked []string
	result, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root:        root,
		Name:        "claude",
		Missing:     ops.MissingAsk,
		Interactive: true,
		Confirm: func(missing []string) (bool, error) {
			asked = missing
			return true, nil
		},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if len(asked) != 1 || asked[0] != "api" {
		t.Errorf("asked = %v, want [api]", asked)
	}
	if len(result.Repos) != 2 {
		t.Errorf("repos = %v", result.Repos)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", "CLAUDE.md")); err != nil {
		t.Errorf("api was not materialized after the fetch: %v", err)
	}
	if _, ok := readState(t, root).Agents["claude"]; !ok {
		t.Error("claude is not active")
	}
}

func TestMissingAskNo(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	prepareMissingClone(t, r, root, "api")

	called := false
	_, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root:        root,
		Name:        "claude",
		Missing:     ops.MissingAsk,
		Interactive: true,
		Confirm: func([]string) (bool, error) {
			called = true
			return false, nil
		},
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoMissingClones, "error.repo.missing_clones")
	if !called {
		t.Error("the confirmation was not asked")
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("the repo was cloned after a no")
	}
	st := readState(t, root)
	if len(st.Agents) != 0 || len(st.Materialized) != 0 {
		t.Errorf("state changed on abort: %+v", st)
	}
}

func TestMissingAskNonInteractive(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	prepareMissingClone(t, r, root, "api")

	_, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root:        root,
		Name:        "claude",
		Missing:     ops.MissingAsk,
		Interactive: false,
		Confirm: func([]string) (bool, error) {
			t.Fatal("the confirmation must not be asked without a terminal")
			return false, nil
		},
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoMissingClones, "error.repo.missing_clones")
	if _, err := os.Stat(filepath.Join(root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("the repo was cloned without a terminal")
	}
}

func TestMissingFetch(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	prepareMissingClone(t, r, root, "api")

	_, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root:    root,
		Name:    "claude",
		Missing: ops.MissingFetch,
		Confirm: func([]string) (bool, error) {
			t.Fatal("--missing fetch must not ask")
			return false, nil
		},
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", "CLAUDE.md")); err != nil {
		t.Errorf("api was not materialized: %v", err)
	}
}

func TestMissingAbort(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	prepareMissingClone(t, r, root, "api")

	_, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root:        root,
		Name:        "claude",
		Missing:     ops.MissingAbort,
		Interactive: true,
		Confirm: func([]string) (bool, error) {
			t.Fatal("--missing abort must not ask")
			return false, nil
		},
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoMissingClones, "error.repo.missing_clones")
	if _, err := os.Stat(filepath.Join(root, "repos", "api")); !os.IsNotExist(err) {
		t.Error("the repo was cloned on abort")
	}
}

func TestMissingFetchFailure(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	prepareMissingClone(t, r, root, "api")

	if err := os.RemoveAll(filepath.Join(root, "repos", "bot")); err != nil {
		t.Fatal(err)
	}
	setRepoURL(t, root, "bot", fileURL(filepath.Join(t.TempDir(), "gone.git")))

	_, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root:      root,
		Name:      "claude",
		Missing:   ops.MissingFetch,
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoFetchFailed, "error.repo.fetch_failed")
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatal("not a failure error")
	}
	if !strings.Contains(ferr.Params["repos"], "bot") || ferr.Params["stderr"] == "" {
		t.Errorf("params = %v", ferr.Params)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Error("api was materialized despite the failed fetch")
	}
	st := readState(t, root)
	if len(st.Agents) != 0 || len(st.Materialized) != 0 {
		t.Errorf("state changed after a failed fetch: %+v", st)
	}
}

func TestLinkMissingAbortDoesNotMaterialize(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.UnlinkProject(r, root); err != nil {
		t.Fatal(err)
	}
	prepareMissingClone(t, r, root, "bot")

	_, err := ops.LinkProject(r, ops.ProjectLinkOptions{
		Root:    root,
		Missing: ops.MissingAbort,
		Confirm: func([]string) (bool, error) {
			t.Fatal("--missing abort must not ask")
			return false, nil
		},
		URLPolicy: allowFile,
	})
	requireFailure(t, err, failure.CodeRepoMissingClones, "error.repo.missing_clones")
	if _, err := os.Stat(filepath.Join(root, "repos", "api", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Error("api was materialized despite the missing clone in bot")
	}
	if st := readState(t, root); len(st.Materialized) != 0 {
		t.Errorf("materialized = %+v, want none", st.Materialized)
	}
}

func TestLinkMissingFetch(t *testing.T) {
	skipShort(t)
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.UnlinkProject(r, root); err != nil {
		t.Fatal(err)
	}
	prepareMissingClone(t, r, root, "bot")

	result, err := ops.LinkProject(r, ops.ProjectLinkOptions{
		Root:      root,
		Missing:   ops.MissingFetch,
		URLPolicy: allowFile,
	})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	if result.Entries != 6 {
		t.Errorf("entries = %d, want 6", result.Entries)
	}
	for _, name := range []string{"api", "bot"} {
		if _, err := os.Stat(filepath.Join(root, "repos", name, "CLAUDE.md")); err != nil {
			t.Errorf("%s was not materialized: %v", name, err)
		}
	}
}
