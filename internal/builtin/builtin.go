// Package builtin embeds the commands that ship with Trama itself. They are
// materialized like loom commands unless a loom file with the same name wins.
package builtin

import (
	"embed"
	"path"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/canonical"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
)

//go:embed commands/*.md
var files embed.FS

// Command is one embedded canonical command.
type Command struct {
	Name        string
	Description string
	Version     string
	FileName    string
	Data        []byte
	Doc         canonical.Document
}

// List parses every embedded command, sorted by name.
func List() ([]Command, error) {
	entries, err := files.ReadDir("commands")
	if err != nil {
		return nil, err
	}
	var out []Command
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(path.Ext(entry.Name()), ".md") {
			continue
		}
		data, err := files.ReadFile("commands/" + entry.Name())
		if err != nil {
			return nil, err
		}
		doc, err := canonical.Parse(data)
		if err != nil {
			return nil, err
		}
		name := doc.Name
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), path.Ext(entry.Name()))
		}
		if !format.SafeName(name) || doc.Description == "" || doc.Source != "builtin" || doc.Version == "" {
			return nil, canonicalError(entry.Name())
		}
		out = append(out, Command{
			Name: name, Description: doc.Description, Version: doc.Version,
			FileName: entry.Name(), Data: data, Doc: doc,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Lookup returns one embedded command by name or by file name.
func Lookup(name string) (Command, bool) {
	all, err := List()
	if err != nil {
		return Command{}, false
	}
	fileName := name
	if !strings.HasSuffix(fileName, ".md") {
		fileName += ".md"
	}
	for _, command := range all {
		if command.Name == name || command.FileName == fileName {
			return command, true
		}
	}
	return Command{}, false
}

type builtinError string

func (e builtinError) Error() string { return "invalid builtin command: " + string(e) }

func canonicalError(name string) error { return builtinError(name) }
