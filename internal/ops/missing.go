package ops

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Missing-policy values for agent :add and project :link.
const (
	MissingAsk   = "ask"
	MissingFetch = "fetch"
	MissingAbort = "abort"
)

// ensureClones applies the missing-clone policy before any materialization.
func ensureClones(
	r gitx.Runner,
	root string,
	names []string,
	missing string,
	interactive bool,
	confirm func([]string) (bool, error),
	policy urlnorm.Policy,
) error {
	absent := missingRepos(root, names)
	if len(absent) == 0 {
		return nil
	}

	switch missing {
	case "", MissingAsk:
		if !interactive || confirm == nil {
			return missingClonesError(absent)
		}
		ok, err := confirm(absent)
		if err != nil {
			return err
		}
		if !ok {
			return missingClonesError(absent)
		}
		return fetchMissingClones(r, root, absent, interactive, policy)
	case MissingFetch:
		return fetchMissingClones(r, root, absent, interactive, policy)
	case MissingAbort:
		return missingClonesError(absent)
	default:
		return invalidValue("--missing", missing)
	}
}

func missingRepos(root string, names []string) []string {
	seen := map[string]bool{}
	var absent []string
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		info, err := os.Stat(filepath.Join(root, "repos", name))
		if err != nil || !info.IsDir() {
			absent = append(absent, name)
		}
	}
	return absent
}

// fetchMissingClones reuses repo :fetch for the given repositories. If any clone
// fails, no materialization happens.
func fetchMissingClones(r gitx.Runner, root string, names []string, interactive bool, policy urlnorm.Policy) error {
	results, err := FetchRepos(r, RepoOptions{
		Root:        root,
		Interactive: interactive,
		URLPolicy:   policy,
		Only:        names,
	})
	if err != nil {
		return err
	}

	var failed []string
	var first error
	for _, result := range results {
		if result.Err != nil {
			failed = append(failed, result.Name)
			if first == nil {
				first = result.Err
			}
		}
	}
	if len(failed) > 0 {
		stderr := ""
		var ferr *failure.Error
		if errors.As(first, &ferr) {
			stderr = ferr.Params["stderr"]
		}
		if stderr == "" && first != nil {
			stderr = first.Error()
		}
		return failure.New(failure.CodeRepoFetchFailed, "error.repo.fetch_failed", map[string]string{
			"repos":  strings.Join(failed, ", "),
			"stderr": stderr,
		})
	}
	return nil
}

func missingClonesError(names []string) *failure.Error {
	return failure.New(failure.CodeRepoMissingClones, "error.repo.missing_clones", map[string]string{
		"repos": strings.Join(names, ", "),
	})
}
