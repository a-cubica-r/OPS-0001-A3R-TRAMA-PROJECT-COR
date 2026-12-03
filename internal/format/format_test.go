package format

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

func validManifest() Manifest {
	return Manifest{
		Format: 1,
		Name:   "demo",
		Repos: []Repo{{
			Name:      "api",
			URL:       "https://github.com/x/api",
			Branch:    "main",
			Knowledge: "main",
		}},
		Skills: map[string]Skill{
			"helper": {
				Source: "git",
				URL:    "https://github.com/x/skills",
				Path:   "helper",
				Ref:    "v1",
			},
		},
	}
}

func validKnowledge() Knowledge {
	return Knowledge{
		Format: 1,
		Skills: []string{"*"},
		Agents: []string{"claude", "opencode"},
		Expose: Expose{
			Documents: []string{"hu/**"},
			Tools:     []string{"*"},
		},
	}
}

func validPointer() Pointer {
	return Pointer{Format: 1, Loom: "https://github.com/x/loom"}
}

func validState() State {
	return State{
		Format:      1,
		CreatedWith: "1.0.0",
		Agents: map[string]AgentState{
			"claude":   {Mode: "project"},
			"opencode": {Mode: "repo", Repos: "all"},
		},
		Materialized: []Materialized{{
			Target:   "repos/api/CLAUDE.md",
			Kind:     "file",
			Strategy: "reference",
			Agent:    "claude",
			Hash:     "sha256:x",
		}},
		ExcludeBlocks: []ExcludeBlock{{
			Repo:  "api",
			Lines: []string{"/CLAUDE.md"},
		}},
	}
}

func requireFailure(t *testing.T, err error, code, key string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code {
		t.Errorf("code = %q, want %q", ferr.Code, code)
	}
	if ferr.Key != key {
		t.Errorf("key = %q, want %q", ferr.Key, key)
	}
}

func TestSafeName(t *testing.T) {
	cases := []struct {
		name string
		safe bool
	}{
		{"demo", true},
		{"demo-2", true},
		{"my project", true},
		{"", false},
		{".", false},
		{"..", false},
		{"a/b", false},
		{`a\b`, false},
		{"a:b", false},
		{"CON", false},
		{"con.txt", false},
		{"LPT9", false},
		{"repo.", false},
		{"repo ", false},
		{"a<b", false},
		{"a|b", false},
		{"concept", true},
		{"com0", true},
	}

	for _, tc := range cases {
		if got := SafeName(tc.name); got != tc.safe {
			t.Errorf("SafeName(%q) = %t, want %t", tc.name, got, tc.safe)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name      string
		value     any
		newTarget func() any
	}{
		{"loom.json", validManifest(), func() any { return &Manifest{} }},
		{"knowledge.json", validKnowledge(), func() any { return &Knowledge{} }},
		{".trama-loomref.json", validPointer(), func() any { return &Pointer{} }},
		{"state.json", validState(), func() any { return &State{} }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name)
			if err := store.WriteJSON(path, tc.value); err != nil {
				t.Fatalf("WriteJSON: %v", err)
			}

			target := tc.newTarget()
			if err := store.ReadJSON(path, target); err != nil {
				t.Fatalf("ReadJSON: %v", err)
			}

			got := reflect.ValueOf(target).Elem().Interface()
			if !reflect.DeepEqual(tc.value, got) {
				t.Errorf("round trip = %#v, want %#v", got, tc.value)
			}
		})
	}
}

func TestManifestValidateWithFilePolicy(t *testing.T) {
	manifest := Manifest{
		Format: 1,
		Name:   "demo",
		Repos: []Repo{
			{Name: "api", URL: "file:///tmp/api.git", Branch: "main", Knowledge: "main"},
		},
		Skills: map[string]Skill{},
	}

	if err := manifest.Validate(); !failure.Is(err, failure.CodeURLScheme) {
		t.Errorf("Validate with a file URL = %v, want E_URL_SCHEME", err)
	}
	if err := manifest.ValidateWith(urlnorm.Policy{AllowFile: true}); err != nil {
		t.Errorf("ValidateWith(AllowFile) = %v", err)
	}

	manifest.Repos = append(manifest.Repos, Repo{Name: "other", URL: "file:///tmp/api", Branch: "main", Knowledge: "main"})
	if err := manifest.ValidateWith(urlnorm.Policy{AllowFile: true}); !failure.Is(err, failure.CodeFormatInvalid) {
		t.Errorf("duplicate file URL = %v, want E_FORMAT_INVALID", err)
	}
}

func TestManifestValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Manifest)
		code   string
		key    string
	}{
		{"valid", func(*Manifest) {}, "", ""},
		{"valid skill subpath", func(m *Manifest) {
			s := m.Skills["helper"]
			s.Path = "sub/helper"
			m.Skills["helper"] = s
		}, "", ""},
		{"format missing", func(m *Manifest) { m.Format = 0 }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"format newer", func(m *Manifest) { m.Format = 2 }, failure.CodeFormatNewer, "error.format.newer"},
		{"empty name", func(m *Manifest) { m.Name = "" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name parent", func(m *Manifest) { m.Repos[0].Name = ".." }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name absolute", func(m *Manifest) { m.Repos[0].Name = "/abs" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name separator", func(m *Manifest) { m.Repos[0].Name = "a/b" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name drive", func(m *Manifest) { m.Repos[0].Name = "C:repo" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name reserved", func(m *Manifest) { m.Repos[0].Name = "CON" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name reserved with extension", func(m *Manifest) { m.Repos[0].Name = "con.txt" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name reserved com1", func(m *Manifest) { m.Repos[0].Name = "COM1" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name trailing dot", func(m *Manifest) { m.Repos[0].Name = "repo." }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name trailing space", func(m *Manifest) { m.Repos[0].Name = "repo " }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name forbidden char", func(m *Manifest) { m.Repos[0].Name = "a<b" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name forbidden star", func(m *Manifest) { m.Repos[0].Name = "a*b" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"repo name similar to reserved", func(m *Manifest) { m.Repos[0].Name = "concept" }, "", ""},
		{"repo name com0 is allowed", func(m *Manifest) { m.Repos[0].Name = "com0" }, "", ""},
		{"duplicate name", func(m *Manifest) { m.Repos = append(m.Repos, m.Repos[0]) }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"duplicate normalized url", func(m *Manifest) {
			m.Repos = append(m.Repos, Repo{Name: "other", URL: "git@github.com:x/api", Branch: "main", Knowledge: "main"})
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"missing url", func(m *Manifest) { m.Repos[0].URL = "" }, failure.CodeURLInvalid, "error.url.invalid"},
		{"invalid knowledge", func(m *Manifest) { m.Repos[0].Knowledge = "other" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"skill absolute path", func(m *Manifest) {
			s := m.Skills["helper"]
			s.Path = "/abs"
			m.Skills["helper"] = s
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"skill parent path", func(m *Manifest) {
			s := m.Skills["helper"]
			s.Path = "../x"
			m.Skills["helper"] = s
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"skill empty segment", func(m *Manifest) {
			s := m.Skills["helper"]
			s.Path = "a//b"
			m.Skills["helper"] = s
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"skill control path", func(m *Manifest) {
			s := m.Skills["helper"]
			s.Path = "a\x01b"
			m.Skills["helper"] = s
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"skill invalid source", func(m *Manifest) {
			s := m.Skills["helper"]
			s.Source = "ftp"
			m.Skills["helper"] = s
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"skill id reserved", func(m *Manifest) {
			m.Skills["CON"] = m.Skills["helper"]
			delete(m.Skills, "helper")
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"skill git without url", func(m *Manifest) {
			s := m.Skills["helper"]
			s.URL = ""
			m.Skills["helper"] = s
		}, failure.CodeFormatInvalid, "error.format.invalid"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validManifest()
			tc.mutate(&m)

			err := m.Validate()
			if tc.code == "" {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			requireFailure(t, err, tc.code, tc.key)
		})
	}
}

func TestFormatNewerParams(t *testing.T) {
	m := validManifest()
	m.Format = 2

	err := m.Validate()
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatalf("error = %v, want *failure.Error", err)
	}
	if ferr.Params["file"] != "loom.json" {
		t.Errorf("file = %q, want loom.json", ferr.Params["file"])
	}
	if ferr.Params["found"] != "2" {
		t.Errorf("found = %q, want 2", ferr.Params["found"])
	}
	if ferr.Params["supported"] != "1" {
		t.Errorf("supported = %q, want 1", ferr.Params["supported"])
	}
}

func TestKnowledgeValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Knowledge)
		code   string
		key    string
	}{
		{"valid wildcard", func(*Knowledge) {}, "", ""},
		{"valid list", func(k *Knowledge) { k.Skills = []string{"a", "b"} }, "", ""},
		{"wildcard with id", func(k *Knowledge) { k.Skills = []string{"*", "a"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"duplicate id", func(k *Knowledge) { k.Skills = []string{"a", "a"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"unsafe id", func(k *Knowledge) { k.Skills = []string{"../a"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"reserved id", func(k *Knowledge) { k.Skills = []string{"CON"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"empty agent", func(k *Knowledge) { k.Agents = []string{""} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"duplicate agent", func(k *Knowledge) { k.Agents = []string{"claude", "claude"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"expose parent", func(k *Knowledge) { k.Expose.Documents = []string{"../x"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"expose absolute", func(k *Knowledge) { k.Expose.Tools = []string{"/abs"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"format missing", func(k *Knowledge) { k.Format = 0 }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"format newer", func(k *Knowledge) { k.Format = 2 }, failure.CodeFormatNewer, "error.format.newer"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k := validKnowledge()
			tc.mutate(&k)

			err := k.Validate()
			if tc.code == "" {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			requireFailure(t, err, tc.code, tc.key)
		})
	}
}

func TestPointerValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Pointer)
		code   string
		key    string
	}{
		{"valid", func(*Pointer) {}, "", ""},
		{"empty loom", func(p *Pointer) { p.Loom = "" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"invalid loom", func(p *Pointer) { p.Loom = "http://github.com/x/loom" }, failure.CodeURLScheme, "error.url.scheme"},
		{"format missing", func(p *Pointer) { p.Format = 0 }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"format newer", func(p *Pointer) { p.Format = 2 }, failure.CodeFormatNewer, "error.format.newer"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := validPointer()
			tc.mutate(&p)

			err := p.Validate()
			if tc.code == "" {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			requireFailure(t, err, tc.code, tc.key)
		})
	}
}

func TestPointerValidateWithFilePolicy(t *testing.T) {
	pointer := Pointer{Format: 1, Loom: "file:///tmp/loom"}
	if err := pointer.Validate(); !failure.Is(err, failure.CodeURLScheme) {
		t.Errorf("Validate with a file URL = %v, want E_URL_SCHEME", err)
	}
	if err := pointer.ValidateWith(urlnorm.Policy{AllowFile: true}); err != nil {
		t.Errorf("ValidateWith(AllowFile) = %v", err)
	}
}

func TestStateValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*State)
		code   string
		key    string
	}{
		{"valid", func(*State) {}, "", ""},
		{"invalid mode", func(s *State) { s.Agents["claude"] = AgentState{Mode: "other"} }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"project with repos", func(s *State) {
			s.Agents["claude"] = AgentState{Mode: "project", Repos: "all"}
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"bad repos list", func(s *State) {
			s.Agents["opencode"] = AgentState{Mode: "repo", Repos: "a,,b"}
		}, failure.CodeFormatInvalid, "error.format.invalid"},
		{"materialized parent", func(s *State) { s.Materialized[0].Target = "../x" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"materialized absolute", func(s *State) { s.Materialized[0].Target = "/x" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"empty kind", func(s *State) { s.Materialized[0].Kind = "" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"exclude repo parent", func(s *State) { s.ExcludeBlocks[0].Repo = ".." }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"createdWith empty", func(s *State) { s.CreatedWith = "" }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"format missing", func(s *State) { s.Format = 0 }, failure.CodeFormatInvalid, "error.format.invalid"},
		{"format newer", func(s *State) { s.Format = 2 }, failure.CodeFormatNewer, "error.format.newer"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := validState()
			tc.mutate(&s)

			err := s.Validate()
			if tc.code == "" {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			requireFailure(t, err, tc.code, tc.key)
		})
	}
}
