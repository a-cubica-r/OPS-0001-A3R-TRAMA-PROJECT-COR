package ops

import (
	"archive/tar"
	"bytes"
	"testing"
)

func tarWithName(t *testing.T, name string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := tar.NewWriter(&buf)
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractTarRejectsUnsafeNames(t *testing.T) {
	names := []string{
		"..",
		"../outside",
		`..\outside`,
		"C:/outside",
		"pack:stream",
		"a/../../../outside",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			if _, err := extractTar(tarWithName(t, name), t.TempDir()); err == nil {
				t.Errorf("extractTar accepted %q", name)
			}
		})
	}
}

func TestExtractTarAcceptsSafeName(t *testing.T) {
	dst := t.TempDir()
	skipped, err := extractTar(tarWithName(t, "pack/SKILL.md"), dst)
	if err != nil {
		t.Fatalf("extractTar: %v", err)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped = %v", skipped)
	}
}
