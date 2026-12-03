// Package ledger records what knowledge :import wrote into the loom, so
// cmd-trama-normalize can tell imported material from the rest.
package ledger

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// Path is the ledger file inside the loom.
const Path = "knowledge/main/context/imported/ledger.json"

// SupportedFormat is the only ledger format understood by 1.2.1.
const SupportedFormat = 1

// Kinds of imported paths.
const (
	KindStructural = "structural"
	KindImported   = "imported"
	KindSkill      = "skill"
	KindMCP        = "mcp"
	KindDocuments  = "documents"
	KindTools      = "tools"
)

// Status values.
const (
	Pending = "pending"
	Settled = "settled"
)

// Entry is one imported file.
type Entry struct {
	Path       string `json:"path"`
	Source     string `json:"source"`
	From       string `json:"from"`
	Kind       string `json:"kind"`
	SHA256     string `json:"sha256"`
	ImportedAt string `json:"imported_at"`
	Trama      string `json:"trama"`
	Status     string `json:"status"`
}

// Ledger is the versioned file of imported entries.
type Ledger struct {
	Format  int     `json:"format"`
	Entries []Entry `json:"entries"`
}

// Load reads the ledger of a loom checkout. A missing file is an empty ledger.
func Load(loom string) (Ledger, error) {
	path := filepath.Join(loom, filepath.FromSlash(Path))
	var value Ledger
	if err := store.ReadFormatted(path, SupportedFormat, &value); err != nil {
		if failure.Is(err, failure.CodeStoreNotFound) {
			return Ledger{Format: SupportedFormat}, nil
		}
		return Ledger{}, err
	}
	if value.Format == 0 {
		value.Format = SupportedFormat
	}
	if err := value.Validate(); err != nil {
		return Ledger{}, failure.New(failure.CodeFormatInvalid, "error.format.invalid",
			map[string]string{"file": Path})
	}
	return value, nil
}

// Save writes the ledger atomically, sorted by path.
func Save(loom string, value Ledger) error {
	value.Format = SupportedFormat
	sort.SliceStable(value.Entries, func(i, j int) bool { return value.Entries[i].Path < value.Entries[j].Path })
	if err := value.Validate(); err != nil {
		return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": Path})
	}
	return store.WriteJSON(filepath.Join(loom, filepath.FromSlash(Path)), value)
}

// Validate checks the format and every entry.
func (l *Ledger) Validate() error {
	if l.Format <= 0 || l.Format > SupportedFormat {
		return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": Path})
	}
	seen := map[string]bool{}
	for _, entry := range l.Entries {
		if !safeRelative(entry.Path) || seen[entry.Path] {
			return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": Path})
		}
		seen[entry.Path] = true
		if entry.Source == "" || entry.SHA256 == "" || entry.ImportedAt == "" || entry.Trama == "" {
			return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": Path})
		}
		if entry.From != "repo" && entry.From != "path" {
			return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": Path})
		}
		switch entry.Kind {
		case KindStructural, KindImported, KindSkill, KindMCP, KindDocuments, KindTools:
		default:
			return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": Path})
		}
		if entry.Status != Pending && entry.Status != Settled {
			return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": Path})
		}
	}
	return nil
}

// Upsert adds entry or replaces the one with the same path.
func (l *Ledger) Upsert(entry Entry) {
	for i := range l.Entries {
		if l.Entries[i].Path == entry.Path {
			l.Entries[i] = entry
			return
		}
	}
	l.Entries = append(l.Entries, entry)
}

// Settle marks one path as settled. It reports whether the entry existed.
func (l *Ledger) Settle(path string) bool {
	for i := range l.Entries {
		if l.Entries[i].Path == path {
			l.Entries[i].Status = Settled
			return true
		}
	}
	return false
}

// SettleAll marks every pending entry as settled and returns how many changed.
func (l *Ledger) SettleAll() int {
	count := 0
	for i := range l.Entries {
		if l.Entries[i].Status == Pending {
			l.Entries[i].Status = Settled
			count++
		}
	}
	return count
}

// Pending returns the pending entries, sorted by path.
func (l Ledger) Pending() []Entry {
	var out []Entry
	for _, entry := range l.Entries {
		if entry.Status == Pending {
			out = append(out, entry)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func safeRelative(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || strings.Contains(path, ":") {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// Exists reports whether the ledger file is present.
func Exists(loom string) bool {
	_, err := os.Stat(filepath.Join(loom, filepath.FromSlash(Path)))
	return err == nil
}
