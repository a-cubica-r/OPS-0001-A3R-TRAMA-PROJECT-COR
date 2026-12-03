package driver

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
)

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func knowledge() format.Knowledge {
	return format.Knowledge{
		Format: 1,
		Skills: []string{"*"},
		Agents: []string{"claude", "opencode"},
		Expose: format.Expose{
			Documents: []string{"guides/**", "api/*.yaml"},
			Tools:     []string{"scripts/**"},
		},
	}
}

// fixture creates base/loom and returns base, loom and the repo destination.
func fixture(t *testing.T) (base, loom, repo string) {
	t.Helper()

	base = t.TempDir()
	loom = filepath.Join(base, "loom")
	repo = filepath.Join(base, "repos", "api")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	writeFile(t, loom, "knowledge/main/AGENTS.md", "# shared\n")
	writeFile(t, loom, "knowledge/main/adapters/claude/role.md", "# claude role\n")
	writeFile(t, loom, "knowledge/main/adapters/claude/zz-extra.md", "# extra\n")
	writeFile(t, loom, "knowledge/main/adapters/opencode/role.md", "# opencode role\n")
	writeFile(t, loom, "documents/guides/guide.md", "# guide\n")
	writeFile(t, loom, "documents/api/spec.yaml", "openapi: 3\n")
	writeFile(t, loom, "tools/scripts/run.sh", "#!/bin/sh\n")
	writeFile(t, loom, "skills/alpha/SKILL.md", "# alpha\n")
	writeFile(t, loom, "skills/beta/SKILL.md", "# beta\n")
	writeFile(t, loom, "skills/not-a-skill/readme.txt", "not a skill\n")
	return base, loom, repo
}

func golden(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("golden %s: %v", name, err)
	}
	return data
}

func TestRenderInstructions(t *testing.T) {
	base, loom, repo := fixture(t)
	k := knowledge()

	cases := []struct {
		name  string
		agent string
		mode  string
		dest  string
		file  string
	}{
		{"claude repo", "claude", "repo", repo, "claude-repo.md"},
		{"claude project", "claude", "project", base, "claude-project.md"},
		{"opencode repo", "opencode", "repo", repo, "opencode-repo.json"},
		{"opencode project", "opencode", "project", base, "opencode-project.json"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, ok := Lookup(tc.agent)
			if !ok {
				t.Fatalf("driver %q not found", tc.agent)
			}
			got, err := RenderInstructions(d, tc.mode, tc.dest, loom, k)
			if err != nil {
				t.Fatalf("RenderInstructions: %v", err)
			}
			want := golden(t, tc.file)
			if string(got) != string(want) {
				t.Errorf("content:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestRenderEscapesSpaces(t *testing.T) {
	_, loom, repo := fixture(t)
	writeFile(t, loom, "documents/notes with space.md", "# notes\n")

	k := knowledge()
	k.Expose.Documents = []string{"notes with space.md"}

	d, _ := Lookup("claude")
	got, err := RenderInstructions(d, "repo", repo, loom, k)
	if err != nil {
		t.Fatalf("RenderInstructions: %v", err)
	}
	want := "@../../loom/documents/notes\\ with\\ space.md\n"
	if !strings.Contains(string(got), want) {
		t.Errorf("content %q does not contain %q", got, want)
	}

	d, _ = Lookup("opencode")
	got, err = RenderInstructions(d, "repo", repo, loom, k)
	if err != nil {
		t.Fatalf("RenderInstructions: %v", err)
	}
	if !strings.Contains(string(got), `"../../loom/documents/notes with space.md"`) {
		t.Errorf("opencode content %q does not contain the unescaped path", got)
	}
}

func TestSelectedSkills(t *testing.T) {
	_, loom, _ := fixture(t)

	all, err := SelectedSkills(knowledge(), loom)
	if err != nil {
		t.Fatalf("SelectedSkills(*): %v", err)
	}
	if !reflect.DeepEqual(all, []string{"alpha", "beta"}) {
		t.Errorf("SelectedSkills(*) = %v, want [alpha beta]", all)
	}

	listed, err := SelectedSkills(format.Knowledge{Skills: []string{"beta"}}, loom)
	if err != nil {
		t.Fatalf("SelectedSkills(list): %v", err)
	}
	if !reflect.DeepEqual(listed, []string{"beta"}) {
		t.Errorf("SelectedSkills(list) = %v", listed)
	}
}

func TestLookupAndData(t *testing.T) {
	claude, ok := Lookup("claude")
	if !ok {
		t.Fatal("claude not found")
	}
	if claude.Targets["repo"][Instructions] != "CLAUDE.md" {
		t.Errorf("claude repo instructions = %q", claude.Targets["repo"][Instructions])
	}
	if got := claude.Prefer[Skills]; len(got) != 2 || got[0] != "link" || got[1] != "copy" {
		t.Errorf("claude skills preference = %v", got)
	}
	opencode, ok := Lookup("opencode")
	if !ok {
		t.Fatal("opencode not found")
	}
	if got := opencode.Prefer[Skills]; len(got) != 2 || got[0] != "link" || got[1] != "copy" {
		t.Errorf("opencode skills preference = %v", got)
	}
	if _, ok := Lookup("unknown"); ok {
		t.Error("Lookup(unknown) = true")
	}
}
