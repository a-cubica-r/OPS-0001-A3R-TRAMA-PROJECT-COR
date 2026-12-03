package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/project"
)

// checkProjectDestination refuses a project inside a git working tree or inside
// another Trama project. It checks the nearest existing parent of dir before
// anything is created.
func checkProjectDestination(r gitx.Runner, dir string) error {
	parent, err := nearestExistingDir(dir)
	if err != nil {
		return err
	}

	res, err := r.Run(context.Background(), parent, gitx.Opts{}, "rev-parse", "--show-toplevel")
	if err == nil {
		repo := strings.TrimSpace(res.Stdout)
		if repo != "" {
			return failure.New(failure.CodeProjectInsideRepo, "error.project.inside_repo",
				map[string]string{"repo": repo})
		}
	}

	if root, err := project.Locate(parent); err == nil {
		return failure.New(failure.CodeProjectNested, "error.project.nested",
			map[string]string{"project": root})
	}
	return nil
}

// nearestExistingDir walks up from dir until it finds an existing directory.
func nearestExistingDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	current := filepath.Clean(abs)
	for {
		info, err := os.Stat(current)
		if err == nil && info.IsDir() {
			return current, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return current, nil
		}
		current = parent
	}
}
