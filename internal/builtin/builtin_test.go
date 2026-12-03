package builtin

import (
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/canonical"
)

func TestNormalizeCommand(t *testing.T) {
	command, ok := Lookup("cmd-trama-normalize")
	if !ok {
		t.Fatal("cmd-trama-normalize is not embedded")
	}
	if command.Version == "" || command.Doc.Source != "builtin" {
		t.Errorf("command = %+v", command)
	}
	if command.Doc.Description == "" || command.FileName != "cmd-trama-normalize.md" {
		t.Errorf("doc = %+v", command.Doc)
	}
	rendered, err := canonical.Parse(command.Data)
	if err != nil || rendered.Name != command.Name {
		t.Fatalf("canonical parse = %+v %v", rendered, err)
	}
	for _, needle := range []string{
		"trama knowledge :imports", "trama knowledge :settle", "Never rewrite",
		"Never touch `repos/`", "trama project :link", "loom :push",
	} {
		if !strings.Contains(command.Doc.Body, needle) {
			t.Errorf("body does not mention %q", needle)
		}
	}
}
