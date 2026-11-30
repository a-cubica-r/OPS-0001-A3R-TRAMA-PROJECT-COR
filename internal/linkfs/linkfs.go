// Package linkfs implements the file primitives used by materialization:
// directory links (junctions on Windows), tree copies and stable hashes. It
// knows nothing about agents.
package linkfs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Strategy is how a materialized piece is produced.
type Strategy string

const (
	Reference Strategy = "reference"
	Link      Strategy = "link"
	Copy      Strategy = "copy"
)

// ErrNotLink is returned by RemoveLink when the path is not a link.
var ErrNotLink = errors.New("not a link")

// Capabilities reports whether directory and file links can be created. It
// probes inside probeDir and removes everything it creates.
func Capabilities(probeDir string) (dirLink, fileLink bool) {
	tmp, err := os.MkdirTemp(probeDir, ".trama-probe-*")
	if err != nil {
		return false, false
	}
	defer os.RemoveAll(tmp)

	target := filepath.Join(tmp, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		return false, false
	}
	link := filepath.Join(tmp, "link")
	if err := LinkDir(target, link); err == nil {
		dirLink = true
		_ = RemoveLink(link)
	}

	file := filepath.Join(tmp, "file")
	if err := os.WriteFile(file, []byte("probe\n"), 0o644); err != nil {
		return dirLink, false
	}
	fileLinkPath := filepath.Join(tmp, "file-link")
	if err := os.Symlink(file, fileLinkPath); err == nil {
		fileLink = true
		_ = os.Remove(fileLinkPath)
	}
	return dirLink, fileLink
}

// RemoveLink removes a symlink or junction without touching its target. It
// returns ErrNotLink for real files and directories.
func RemoveLink(linkPath string) error {
	info, err := os.Lstat(linkPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !isLink(info) {
		return ErrNotLink
	}
	return os.Remove(linkPath)
}

// IsLink reports whether info describes a symlink or a Windows junction.
func IsLink(info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	return isReparse(info)
}

// isLink is the internal alias used by RemoveLink.
func isLink(info os.FileInfo) bool { return IsLink(info) }

// CopyTree copies src to dst (which must not exist) and returns the hash of the
// copy. Symlinks are recreated, never followed.
func CopyTree(src, dst string) (string, error) {
	if _, err := os.Lstat(dst); err == nil {
		return "", fmt.Errorf("%s already exists", dst)
	}

	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := dst
		if rel != "." {
			target = filepath.Join(dst, rel)
		}

		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case info.IsDir():
			return os.MkdirAll(target, 0o755)
		case info.Mode().IsRegular():
			return copyFile(path, target, info.Mode().Perm())
		default:
			return fmt.Errorf("unsupported file type at %s", path)
		}
	})
	if err != nil {
		return "", err
	}
	return HashTree(dst)
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// HashTree hashes a file or a directory deterministically. The result is a
// "sha256:<hex>" string; paths are relative and sorted, and no timestamp or
// absolute path enters the hash.
func HashTree(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if info.Mode().IsRegular() {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		return HashBytes(data), nil
	}
	if !info.IsDir() {
		return "", fmt.Errorf("cannot hash %s", path)
	}

	type entry struct {
		name string
		body string
	}
	var entries []entry
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(path, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			entries = append(entries, entry{rel, "link\x00" + link})
		case info.IsDir():
			return nil
		case info.Mode().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			entries = append(entries, entry{rel, "file\x00" + string(data)})
		default:
			return fmt.Errorf("unsupported file type at %s", p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	h := sha256.New()
	for _, e := range entries {
		fmt.Fprintf(h, "%s\x00%s\x00", e.name, e.body)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// RemoveTree removes path without following symlinks or junctions. It is used
// for copies that Trama created and for tests; it never removes a link target.
func RemoveTree(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() || IsLink(info) {
		return os.Remove(path)
	}

	var dirs []string
	err = filepath.WalkDir(path, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if IsLink(info) {
			if err := os.Remove(p); err != nil {
				return err
			}
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		return os.Remove(p)
	})
	if err != nil {
		return err
	}
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, dir := range dirs {
		if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// HashBytes returns the "sha256:<hex>" hash of data.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// SameTree reports whether two paths hash to the same tree.
func SameTree(a, b string) (bool, error) {
	ha, err := HashTree(a)
	if err != nil {
		return false, err
	}
	hb, err := HashTree(b)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}

// LinkTarget returns the absolute target of a symlink or junction. Only call
// it when the path is already known to be a link.
func LinkTarget(path string) (string, error) {
	target, err := os.Readlink(path)
	if err != nil {
		if target, ok := junctionTarget(path); ok {
			return target, nil
		}
		return "", err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return filepath.Clean(target), nil
}
