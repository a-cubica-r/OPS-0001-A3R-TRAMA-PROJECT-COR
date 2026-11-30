package canonical

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `---
name: review
description: Review code
claude:
  allowed-tools: Read
opencode:
  agent: build
---
Body line
`

func TestParse(t *testing.T) {
	doc, err := Parse([]byte(sample))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc.Name != "review" || doc.Description != "Review code" {
		t.Errorf("doc = %+v", doc)
	}
	if doc.Body != "Body line\n" {
		t.Errorf("body = %q", doc.Body)
	}
	if doc.Claude["allowed-tools"] != "Read" || doc.OpenCode["agent"] != "build" {
		t.Errorf("maps = %v / %v", doc.Claude, doc.OpenCode)
	}
}

func TestRenderGolden(t *testing.T) {
	doc, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		agent    string
		subagent bool
		golden   string
	}{
		{"claude", false, "claude-command.md"},
		{"opencode", true, "opencode-agent.md"},
	}
	for _, tc := range cases {
		got, err := doc.Render(tc.agent, tc.subagent)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("testdata", tc.golden))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s = %q, want %q", tc.golden, got, want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	cases := map[string]string{
		"no frontmatter":     "# hi\n",
		"no close":           "---\nname: a\ndescription: b\n",
		"missing name":       "---\ndescription: b\n---\n",
		"missing desc":       "---\nname: a\n---\n",
		"unknown key":        "---\nname: a\ndescription: b\nother: c\n---\n",
		"nested map":         "---\nname: a\ndescription: b\nclaude:\n  x:\n    y: z\n---\n",
		"map with value":     "---\nname: a\ndescription: b\nclaude: x\n---\n",
		"indented top level": "---\n  name: a\ndescription: b\n---\n",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(input)); err == nil {
				t.Error("Parse accepted an invalid document")
			}
		})
	}
}

func TestSkillMetaIgnoresExtraScalars(t *testing.T) {
	name, description, err := SkillMeta([]byte(`---
name: alpha
description: Alpha
license: MIT
allowed-tools: Read
---
`))
	if err != nil {
		t.Fatalf("SkillMeta: %v", err)
	}
	if name != "alpha" || description != "Alpha" {
		t.Errorf("meta = %q/%q", name, description)
	}
	if _, _, err := SkillMeta([]byte("---\nname: alpha\n---\n")); err == nil ||
		!strings.Contains(err.Error(), "invalid") {
		t.Errorf("missing description error = %v", err)
	}
}
