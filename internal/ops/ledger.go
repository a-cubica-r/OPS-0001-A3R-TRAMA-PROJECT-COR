package ops

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
)

// File states of an import entry.
const (
	ImportFileOK      = "ok"
	ImportFileChanged = "changed"
	ImportFileMissing = "missing"
)

// ImportEntryStatus is one row of knowledge :imports.
type ImportEntryStatus struct {
	Path       string
	Kind       string
	Source     string
	ImportedAt string
	Status     string
	File       string
}

// ListImports reports the ledger entries. Without all, only pending entries are
// returned.
func ListImports(root string, all bool) ([]ImportEntryStatus, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return nil, err
	}
	loom := filepath.Join(dir, "loom")
	value, err := ledger.Load(loom)
	if err != nil {
		return nil, err
	}
	entries := value.Pending()
	if all {
		entries = append([]ledger.Entry(nil), value.Entries...)
	}
	out := make([]ImportEntryStatus, 0, len(entries))
	for _, entry := range entries {
		state, err := importFileState(loom, entry)
		if err != nil {
			return nil, err
		}
		out = append(out, ImportEntryStatus{
			Path: entry.Path, Kind: entry.Kind, Source: entry.Source,
			ImportedAt: entry.ImportedAt, Status: entry.Status, File: state,
		})
	}
	return out, nil
}

func importFileState(loom string, entry ledger.Entry) (string, error) {
	path := filepath.Join(loom, filepath.FromSlash(entry.Path))
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ImportFileMissing, nil
		}
		return "", err
	}
	if !info.Mode().IsRegular() {
		return ImportFileChanged, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if linkfs.HashBytes(data) == entry.SHA256 {
		return ImportFileOK, nil
	}
	return ImportFileChanged, nil
}

// SettleImport marks one path, or every pending entry, as settled.
func SettleImport(root, path string, all bool) (string, int, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return "", 0, err
	}
	loom := filepath.Join(dir, "loom")
	value, err := ledger.Load(loom)
	if err != nil {
		return "", 0, err
	}
	if all {
		count := value.SettleAll()
		if count > 0 {
			if err := ledger.Save(loom, value); err != nil {
				return "", 0, err
			}
		}
		return "", count, nil
	}
	clean := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(path), "./"))
	if !value.Settle(clean) {
		return clean, 0, failure.New(failure.CodeImportUnknown, "error.import.unknown",
			map[string]string{"path": clean})
	}
	if err := ledger.Save(loom, value); err != nil {
		return clean, 0, err
	}
	return clean, 1, nil
}
