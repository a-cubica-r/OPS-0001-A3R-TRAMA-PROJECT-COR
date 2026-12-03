package ops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
)

// planMCPFiles converts the MCP servers of the source root into canonical
// files. Values are converted to references before anything is planned, so no
// literal from env or headers is ever copied.
func planMCPFiles(plan *ImportPlan, source, loom, importedRoot, sourceName string) {
	if _, err := os.Stat(filepath.Join(source, ".mcp.json")); err == nil {
		plan.Cleanup = append(plan.Cleanup, ".mcp.json")
	}
	for _, item := range []struct {
		file  string
		parse func([]byte) ([]mcp.Imported, []mcp.Invalid, error)
		jsonc bool
	}{
		{".mcp.json", mcp.FromClaude, false},
		{"opencode.json", mcp.FromOpenCode, false},
		{"opencode.jsonc", mcp.FromOpenCode, true},
	} {
		data, err := os.ReadFile(filepath.Join(source, item.file))
		if err != nil {
			continue
		}
		if item.jsonc {
			normalized, err := mcp.NormalizeJSONC(data)
			if err != nil || !json.Valid(normalized) {
				plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WImportJSONCInvalid,
					Params: map[string]string{"path": item.file}})
				continue
			}
			data = normalized
		}
		imported, invalid, err := item.parse(data)
		if err != nil {
			if item.jsonc {
				plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WImportJSONCInvalid,
					Params: map[string]string{"path": item.file}})
				continue
			}
			plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WMCPInvalid,
				Params: map[string]string{"name": item.file, "reason": err.Error()}})
			continue
		}
		for _, bad := range invalid {
			plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WMCPInvalid,
				Params: map[string]string{"name": bad.Name, "reason": bad.Reason}})
		}
		for _, server := range imported {
			planImportedMCP(plan, server, item.file, loom, importedRoot, sourceName)
		}
	}
	sort.Strings(plan.MCPs)
	sort.Strings(plan.MCPVars)
}

func planImportedMCP(plan *ImportPlan, item mcp.Imported, sourceFile, loom, importedRoot, sourceName string) {
	data, err := mcp.Marshal(item.Def)
	if err != nil {
		plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WMCPInvalid,
			Params: map[string]string{"name": item.Name, "reason": err.Error()}})
		return
	}
	target := filepath.Join(loom, "knowledge", "main", "mcp", item.Name+".json")
	action := ImportCopy
	if existing, err := os.ReadFile(target); err == nil {
		action = ImportConflict
		if existingDef, err := mcp.Parse(existing); err == nil {
			if canonical, err := mcp.Marshal(existingDef); err == nil && hashBytes(canonical) == hashBytes(data) {
				action = ImportSkipIdentical
			}
		}
		if action == ImportConflict {
			target = filepath.Join(importedRoot, "mcp", item.Name+".json")
		}
	}
	plan.Entries = append(plan.Entries, ImportEntry{
		Source: sourceFile + "#" + item.Name,
		Target: projectRel(target),
		Action: action,
	})
	if action != ImportSkipIdentical {
		plan.mcpFiles = append(plan.mcpFiles, importMCPFile{target: target, def: item.Def, action: action})
	}
	plan.MCPs = addUnique(plan.MCPs, item.Name)
	for _, variable := range item.Vars {
		plan.MCPVars = addUnique(plan.MCPVars, variable)
	}
}

func addUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// writeMCPFiles writes the canonical files of an applied import.
func writeMCPFiles(plan ImportPlan, result *ImportResult, records *importLedger) error {
	for _, file := range plan.mcpFiles {
		data, err := mcp.Marshal(file.def)
		if err != nil {
			return err
		}
		if err := writeImport(file.target, data); err != nil {
			return err
		}
		if records != nil {
			records.add(file.target, ledger.KindMCP, hashBytes(data))
		}
		if file.action == ImportCopy {
			result.Copied++
		}
	}
	result.MCP = append([]string(nil), plan.MCPs...)
	result.MCPVars = append([]string(nil), plan.MCPVars...)
	return nil
}
