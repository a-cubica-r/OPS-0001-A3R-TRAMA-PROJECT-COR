// Package project locates the project root from a directory.
package project

import (
	"os"
	"path/filepath"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

// Locate walks up from start and returns the nearest directory that contains
// .trama/state.json.
func Locate(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", notFound(start)
	}
	dir = filepath.Clean(dir)

	for {
		if hasState(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "", notFound(start)
}

func hasState(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".trama", "state.json"))
	return err == nil && !info.IsDir()
}

func notFound(start string) *failure.Error {
	return failure.New(failure.CodeProjectNotFound, "error.project.not_found", map[string]string{"path": start})
}
