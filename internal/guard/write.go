package guard

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// ErrDirectory is returned when a file operation meets a real directory.
var ErrDirectory = errors.New("target is a directory")

// AllowPaths adds repo-relative slash paths to the write allow-list.
func (g *Guard) AllowPaths(paths ...string) error {
	for _, rel := range paths {
		clean, err := cleanRel(rel)
		if err != nil {
			return err
		}
		g.allowed[clean] = true
	}
	return nil
}

// WriteFile writes data to an allowed repo-relative path atomically.
func (g *Guard) WriteFile(rel string, data []byte) error {
	abs, err := g.resolve(rel, false)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return store.WriteRaw(abs, data)
}

// RemovePath removes an allowed file or link. It refuses a real directory.
func (g *Guard) RemovePath(rel string) error {
	abs, err := g.resolve(rel, true)
	if err != nil {
		return err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.IsDir() && !isReparse(info) {
		return ErrDirectory
	}
	return os.Remove(abs)
}

// RemoveTree removes an allowed directory tree created by Trama. It never
// follows a symlink or junction.
func (g *Guard) RemoveTree(rel string) error {
	abs, err := g.resolve(rel, true)
	if err != nil {
		return err
	}
	return linkfs.RemoveTree(abs)
}

// LinkDir creates an allowed directory link at rel that points at target.
func (g *Guard) LinkDir(rel, target string) error {
	abs, err := g.resolve(rel, true)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err == nil {
		return errors.New("target already exists")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return linkfs.LinkDir(target, abs)
}

// CopyTree copies src to an allowed rel and returns the hash of the copy.
func (g *Guard) CopyTree(rel, src string) (string, error) {
	abs, err := g.resolve(rel, true)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(abs); err == nil {
		return "", errors.New("target already exists")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return linkfs.CopyTree(src, abs)
}

// Tracked reports whether rel is tracked in the repository.
func (g *Guard) Tracked(rel string) bool {
	clean, err := cleanRel(rel)
	if err != nil {
		return false
	}
	_, err = g.runner.Run(context.Background(), g.dir, gitx.Opts{}, "ls-files", "--error-unmatch", "--", clean)
	return err == nil
}

// ExcludePath returns the effective .git/info/exclude path.
func (g *Guard) ExcludePath() (string, error) {
	res, err := g.runner.Run(context.Background(), g.dir, gitx.Opts{}, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return "", err
	}
	exclude := strings.TrimSpace(res.Stdout)
	if exclude == "" {
		return "", errors.New("empty exclude path")
	}
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(g.dir, exclude)
	}
	return exclude, nil
}

// WriteExclude rewrites the managed exclude file atomically.
func (g *Guard) WriteExclude(data []byte) error {
	exclude, err := g.ExcludePath()
	if err != nil {
		return err
	}
	return store.WriteRaw(exclude, data)
}

// RemoveEmptyDir removes an allowed directory only when it is a real, empty
// directory. It reports whether it removed it.
func (g *Guard) RemoveEmptyDir(rel string) (bool, error) {
	abs, err := g.resolve(rel, true)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, err
	}
	if !info.IsDir() || isReparse(info) {
		return false, nil
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return false, err
	}
	if len(entries) > 0 {
		return false, nil
	}
	if err := os.Remove(abs); err != nil {
		return false, err
	}
	return true, nil
}

// resolve checks the allow-list and the path components of rel.
func (g *Guard) resolve(rel string, allowFinalLink bool) (string, error) {
	clean, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	if !g.allowed[clean] {
		return "", guardPathError(clean)
	}
	if err := g.ensureNoLinkPath(clean, allowFinalLink); err != nil {
		return "", err
	}
	return filepath.Join(g.dir, filepath.FromSlash(clean)), nil
}

// ensureNoLinkPath rejects a symlink or junction in any prefix, except the
// final component when the caller is replacing or removing it.
func (g *Guard) ensureNoLinkPath(rel string, allowFinal bool) error {
	parts := strings.Split(rel, "/")
	current := g.dir
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if isReparse(info) && !(allowFinal && i == len(parts)-1) {
			return guardPathError(current)
		}
	}
	return nil
}

// cleanRel validates a slash path inside the repository.
func cleanRel(rel string) (string, error) {
	if rel == "" || strings.Contains(rel, `\`) {
		return "", guardPathError(rel)
	}
	clean := path.Clean(rel)
	if path.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", guardPathError(rel)
	}
	return clean, nil
}
