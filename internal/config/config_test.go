package config_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
)

func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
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

func TestDir(t *testing.T) {
	appdata := `C:\Users\x\AppData\Roaming`
	cases := []struct {
		name string
		goos string
		env  map[string]string
		want string
		code string
		key  string
	}{
		{
			name: "windows appdata",
			goos: "windows",
			env:  map[string]string{"APPDATA": appdata},
			want: filepath.Join(appdata, "trama"),
		},
		{
			name: "linux xdg config home",
			goos: "linux",
			env:  map[string]string{"XDG_CONFIG_HOME": "/home/x/.config2"},
			want: filepath.Join("/home/x/.config2", "trama"),
		},
		{
			name: "linux home fallback",
			goos: "linux",
			env:  map[string]string{"HOME": "/home/x"},
			want: filepath.Join("/home/x", ".config", "trama"),
		},
		{
			name: "windows without appdata",
			goos: "windows",
			env:  map[string]string{},
			code: failure.CodeConfigNoDir,
			key:  "error.config.no_dir",
		},
		{
			name: "linux without xdg or home",
			goos: "linux",
			env:  map[string]string{},
			code: failure.CodeConfigNoDir,
			key:  "error.config.no_dir",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := config.Dir(tc.goos, envFrom(tc.env))
			if tc.code != "" {
				requireFailure(t, err, tc.code, tc.key)
				return
			}
			if err != nil {
				t.Fatalf("Dir: %v", err)
			}
			if got != tc.want {
				t.Errorf("Dir = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLoadMissing(t *testing.T) {
	cfg, err := config.Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg != config.Default() {
		t.Errorf("config = %#v, want %#v", cfg, config.Default())
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	want := config.Config{Format: 1, Lang: "es"}

	if err := config.Save(dir, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := config.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Errorf("config = %#v, want %#v", got, want)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `"format": 1`) || !strings.Contains(text, `"lang": "es"`) {
		t.Errorf("config.json = %q", text)
	}
	if !strings.HasSuffix(text, "\n") {
		t.Errorf("config.json does not end with a newline: %q", text)
	}
}

func TestLoadMigratesInMemoryAndSaveBacksUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	original := []byte(`{"format":1,"lang":"es"}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}

	registry := migrate.NewRegistry()
	registry.SetSupported(migrate.KindConfig, 2)
	if err := registry.Add(migrate.KindConfig, migrate.Migration{
		From: 1,
		Apply: func(data []byte) ([]byte, error) {
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				return nil, err
			}
			doc["format"] = 2
			return json.Marshal(doc)
		},
	}); err != nil {
		t.Fatal(err)
	}
	restore := migrate.SetDefault(registry)
	defer restore()

	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Format != 2 || cfg.Lang != "es" {
		t.Errorf("config = %#v, want format 2 and lang es", cfg)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != string(original) {
		t.Errorf("Load rewrote config.json: %v, %q", err, raw)
	}

	if err := config.Save(dir, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if raw, err := os.ReadFile(path); err != nil || !strings.Contains(string(raw), `"format": 2`) {
		t.Errorf("config.json = %q, %v; want format 2", raw, err)
	}
	if raw, err := os.ReadFile(path + ".bak"); err != nil || string(raw) != string(original) {
		t.Errorf("backup = %q, %v; want the original bytes", raw, err)
	}
}

func TestLoadNewer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"format":2,"lang":"es"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load(dir)
	requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
}

func TestLoadInvalidLang(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"format":1,"lang":"fr"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Lang != "fr" {
		t.Errorf("Lang = %q, want fr", cfg.Lang)
	}

	lang, origin := config.ResolveLang("", "", cfg.Lang)
	if lang != "en" || origin != config.OriginDefault {
		t.Errorf("ResolveLang = %q/%q, want en/default", lang, origin)
	}
}

func TestResolveLang(t *testing.T) {
	cases := []struct {
		name       string
		flag       string
		env        string
		configured string
		wantLang   string
		wantOrigin config.Origin
	}{
		{"flag wins", "es", "en", "en", "es", config.OriginFlag},
		{"env when flag is unsupported", "fr", "es", "en", "es", config.OriginEnv},
		{"config when flag and env are unsupported", "fr", "de", "es", "es", config.OriginConfig},
		{"default when all are unsupported", "", "fr", "de", "en", config.OriginDefault},
		{"flag en wins over env and config", "en", "es", "es", "en", config.OriginFlag},
		{"config when flag and env are empty", "", "", "es", "es", config.OriginConfig},
		{"invalid config is ignored", "", "", "fr", "en", config.OriginDefault},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lang, origin := config.ResolveLang(tc.flag, tc.env, tc.configured)
			if lang != tc.wantLang || origin != tc.wantOrigin {
				t.Errorf("ResolveLang(%q, %q, %q) = %q/%q, want %q/%q",
					tc.flag, tc.env, tc.configured, lang, origin, tc.wantLang, tc.wantOrigin)
			}
		})
	}
}
