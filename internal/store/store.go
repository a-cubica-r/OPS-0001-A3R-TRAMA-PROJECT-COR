// Package store reads and writes the JSON format files.
//
// Reads are strict: unknown fields, truncated documents and trailing data are
// errors. ReadFormatted peeks at "format" before the strict decode, so a newer
// format is reported as E_FORMAT_NEWER even when it adds unknown fields.
// Writes are atomic: a temporary file in the same directory is synced and then
// renamed over the destination, so a failure never leaves a partial file.
// os.Rename replaces an existing destination on Windows (MoveFileEx with
// MOVEFILE_REPLACE_EXISTING) and on Unix.
package store

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
)

// renameFile is a seam for the atomic-write test.
var renameFile = os.Rename

// ReadRaw returns the bytes of path, mapping a missing file to
// E_STORE_NOT_FOUND and other failures to E_STORE_READ.
func ReadRaw(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, failure.New(failure.CodeStoreNotFound, "error.store.not_found",
				map[string]string{"file": path})
		}
		return nil, storeRead(path)
	}
	return data, nil
}

// ReadJSON decodes path into v with DisallowUnknownFields.
func ReadJSON(path string, v any) error {
	data, err := ReadRaw(path)
	if err != nil {
		return err
	}
	return decodeStrict(data, path, v)
}

// ReadFormatted reads path in two steps: first it peeks at the non-strict
// "format" field, then it applies the strict decode. A newer format with new
// fields is E_FORMAT_NEWER, not an unknown-field error.
func ReadFormatted(path string, supported int, v any) error {
	data, err := ReadRaw(path)
	if err != nil {
		return err
	}
	return DecodeFormatted(data, path, supported, v)
}

// DecodeFormatted validates the bytes of a format file already read, such as
// one obtained from a remote object with git show. name is used in errors.
func DecodeFormatted(data []byte, name string, supported int, v any) error {
	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil || header.Format <= 0 {
		return formatInvalid(name)
	}
	if header.Format > supported {
		return formatNewer(name, header.Format, supported)
	}

	return decodeStrict(data, name, v)
}

func decodeStrict(data []byte, path string, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return formatInvalid(path)
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return formatInvalid(path)
	}

	return nil
}

// WriteJSON writes v as two-space JSON with a final newline, atomically.
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return storeWrite(path)
	}
	data = append(data, '\n')

	return WriteRaw(path, data)
}

// WriteRaw writes data atomically, replacing the destination if it exists.
func WriteRaw(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return storeWrite(path)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return storeWrite(path)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return storeWrite(path)
	}
	_ = tmp.Chmod(0o644)
	if err := tmp.Close(); err != nil {
		return storeWrite(path)
	}

	if err := renameFile(tmpName, path); err != nil {
		return storeWrite(path)
	}
	cleanup = false
	return nil
}

func storeRead(path string) *failure.Error {
	return failure.New(failure.CodeStoreRead, "error.store.read", map[string]string{"file": path})
}

func storeWrite(path string) *failure.Error {
	return failure.New(failure.CodeStoreWrite, "error.store.write", map[string]string{"file": path})
}

func formatInvalid(path string) *failure.Error {
	return failure.New(failure.CodeFormatInvalid, "error.format.invalid", map[string]string{"file": path})
}

func formatNewer(path string, found, supported int) *failure.Error {
	return failure.New(failure.CodeFormatNewer, "error.format.newer", map[string]string{
		"file":      path,
		"found":     strconv.Itoa(found),
		"supported": strconv.Itoa(supported),
	})
}
