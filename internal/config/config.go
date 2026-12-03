// Package config manages the global configuration file and the language order.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// SupportedFormat is the config.json format understood by this binary.
const SupportedFormat = 1

// Config is config.json.
type Config struct {
	Format int    `json:"format"`
	Lang   string `json:"lang,omitempty"`
}

// Origin says where the effective language came from.
type Origin string

const (
	OriginFlag    Origin = "flag"
	OriginEnv     Origin = "env"
	OriginConfig  Origin = "config"
	OriginDefault Origin = "default"
)

// Default returns the configuration used when config.json is absent.
func Default() Config {
	return Config{Format: SupportedFormat}
}

// Path returns the config.json path inside dir.
func Path(dir string) string {
	return filepath.Join(dir, "config.json")
}

// Dir returns the configuration directory for goos, using the injected env.
//
// Windows: %APPDATA%\trama. Linux: ${XDG_CONFIG_HOME:-~/.config}/trama.
func Dir(goos string, env func(string) string) (string, error) {
	switch goos {
	case "windows":
		base := env("APPDATA")
		if base == "" {
			return "", noDir()
		}
		return filepath.Join(base, "trama"), nil
	default:
		base := env("XDG_CONFIG_HOME")
		if base == "" {
			home := env("HOME")
			if home == "" {
				return "", noDir()
			}
			base = filepath.Join(home, ".config")
		}
		return filepath.Join(base, "trama"), nil
	}
}

// Load reads config.json. A missing file returns Default, not an error. An
// older format is migrated in memory; the file is only rewritten on Save.
func Load(dir string) (Config, error) {
	path := Path(dir)
	data, err := store.ReadRaw(path)
	if err != nil {
		if failure.Is(err, failure.CodeStoreNotFound) {
			return Default(), nil
		}
		return Config{}, err
	}

	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil || header.Format <= 0 {
		return Config{}, configInvalid(path)
	}
	if supported := migrate.Default().Supported(migrate.KindConfig); header.Format > supported {
		return Config{}, failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
			"file":      path,
			"found":     strconv.Itoa(header.Format),
			"supported": strconv.Itoa(supported),
		})
	}
	out, changed, err := migrate.Default().Run(migrate.KindConfig, data)
	if err != nil {
		return Config{}, err
	}

	var cfg Config
	if changed || header.Format != SupportedFormat {
		if err := json.Unmarshal(out, &cfg); err != nil || cfg.Format <= 0 {
			return Config{}, configInvalid(path)
		}
		return cfg, nil
	}
	if err := store.ReadFormatted(path, SupportedFormat, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Save writes config.json atomically, creating the directory if needed. When a
// file already exists it is copied to config.json.bak first.
func Save(dir string, cfg Config) error {
	if cfg.Format == 0 {
		cfg.Format = SupportedFormat
	}

	path := Path(dir)
	if raw, err := os.ReadFile(path); err == nil {
		if err := store.WriteRaw(path+".bak", raw); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return failure.New(failure.CodeStoreWrite, "error.store.write", map[string]string{"file": path})
	}
	return store.WriteJSON(path, cfg)
}

// ResolveLang applies the order flag -> env -> config -> default and reports
// the origin. An unsupported value is ignored and the next source is used.
func ResolveLang(flag, env, configured string) (string, Origin) {
	if i18n.Supported(flag) {
		return flag, OriginFlag
	}
	if i18n.Supported(env) {
		return env, OriginEnv
	}
	if i18n.Supported(configured) {
		return configured, OriginConfig
	}
	return i18n.DefaultLang, OriginDefault
}

func noDir() *failure.Error {
	return failure.New(failure.CodeConfigNoDir, "error.config.no_dir", nil)
}

func configInvalid(path string) *failure.Error {
	return failure.New(failure.CodeFormatInvalid, "error.format.invalid",
		map[string]string{"file": path})
}
