//go:build !windows

package linkfs

import (
	"os"
	"path/filepath"
)

// LinkDir creates a relative directory symlink at linkPath that points at
// target.
func LinkDir(target, linkPath string) error {
	rel, err := filepath.Rel(filepath.Dir(linkPath), target)
	if err != nil {
		rel = target
	}
	return os.Symlink(rel, linkPath)
}

func isReparse(os.FileInfo) bool {
	return false
}

func junctionTarget(string) (string, bool) {
	return "", false
}
