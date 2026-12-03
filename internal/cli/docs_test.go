package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDocsContainEveryCode(t *testing.T) {
	root := repoRoot(t)
	codes := map[string]bool{"W_MIGRATE_PENDING": true}
	pattern := regexp.MustCompile(`"([EW]_[A-Z0-9_]+)"`)
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
			codes[match[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"docs/en/errors.md", "docs/es/errors.md"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for code := range codes {
			if !strings.Contains(string(data), code) {
				t.Errorf("%s does not document %s", rel, code)
			}
		}
	}
}

func TestDocsAreValidUTF8(t *testing.T) {
	root := repoRoot(t)
	docs := filepath.Join(root, "docs")
	err := filepath.WalkDir(docs, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
			t.Errorf("%s starts with a UTF-8 BOM", rel)
		}
		if !utf8.Valid(data) {
			t.Errorf("%s is not valid UTF-8", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDocsContainEveryAction(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{"docs/en/commands.md", "docs/es/commands.md"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for subject, actions := range grammar.Commands {
			for action := range actions {
				if !strings.Contains(text, subject+" :"+action) && !strings.Contains(text, ":"+action) {
					t.Errorf("%s does not document %s :%s", rel, subject, action)
				}
			}
		}
	}
}

func TestDocsLinksExist(t *testing.T) {
	root := repoRoot(t)
	linkPattern := regexp.MustCompile(`\]\(([^)]+)\)`)
	var files []string
	for _, rel := range []string{"README.md", "README.es.md"} {
		files = append(files, filepath.Join(root, rel))
	}
	for _, dir := range []string{"docs/en", "docs/es"} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
				files = append(files, filepath.Join(root, filepath.FromSlash(dir), entry.Name()))
			}
		}
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range linkPattern.FindAllStringSubmatch(string(data), -1) {
			target := match[1]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			target = strings.SplitN(target, "#", 2)[0]
			path := filepath.Join(filepath.Dir(file), filepath.FromSlash(target))
			if _, err := os.Stat(path); err != nil {
				rel, _ := filepath.Rel(root, file)
				t.Errorf("%s links to missing %s", rel, match[1])
			}
		}
	}
}
