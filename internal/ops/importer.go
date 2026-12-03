package ops

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/guard"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

// Import actions in a plan.
const (
	ImportCopy          = "copy"
	ImportSkill         = "skill"
	ImportSkipIdentical = "skip-identical"
	ImportConflict      = "conflict"
	ImportExcluded      = "excluded"
)

// Import warning codes.
const (
	WImportConflict       = "W_IMPORT_CONFLICT"
	WImportLinkSkipped    = "W_IMPORT_LINK_SKIPPED"
	WImportTooLarge       = "W_IMPORT_TOO_LARGE"
	WImportSecretSkipped  = "W_IMPORT_SECRET_SKIPPED"
	WImportSkillInvalid   = "W_IMPORT_SKILL_INVALID"
	WImportJSONCInvalid   = "W_IMPORT_JSONC_INVALID"
	WImportLegacyAdapter  = "W_IMPORT_LEGACY_ADAPTER"
	WImportCleanupSkipped = "W_IMPORT_CLEANUP_SKIPPED"
	WImportNothing        = "W_IMPORT_NOTHING"
)

const importMaxSize = 1 << 20

var importRepoCandidates = []string{
	"AGENTS.md", "CLAUDE.md", "GEMINI.md", "opencode.json", "opencode.jsonc", ".mcp.json",
	".claude", ".opencode", ".agents", ".cursor/rules", ".cursorrules",
	".windsurfrules", ".clinerules", ".github/copilot-instructions.md",
}

var importSecretPatterns = []string{
	".env*", "*.pem", "*.key", "*.p12", "*.pfx", "id_rsa*", "credentials*",
	"secrets*", "settings.local.json", "CLAUDE.local.md", "*.local.*",
}

// ImportOptions are the inputs of knowledge :import.
type ImportOptions struct {
	Root        string
	Source      string
	From        string // repo or path
	As          string // knowledge, documents or tools
	Clean       string // ask, yes or no
	DryRun      bool
	Interactive bool
	Confirm     func([]string) (bool, error)
	URLPolicy   urlnorm.Policy
	Now         int64 // reserved for deterministic tests
}

// ImportEntry is one planned file.
type ImportEntry struct {
	Source string
	Target string
	Action string
	Reason string
}

// ImportPlan is the pure discovery result.
type ImportPlan struct {
	SourceName string
	Entries    []ImportEntry
	Warnings   []materialize.Warning
	Cleanup    []string
	Skills     []importSkill
	MCPs       []string
	MCPVars    []string
	files      []importFile
	mcpFiles   []importMCPFile
}

type importMCPFile struct {
	target string
	def    mcp.Definition
	action string
}

type importFile struct {
	source string // absolute
	target string // absolute
	rel    string // source-relative slash path
	hash   string
	data   []byte
}

type importSkill struct {
	id     string
	rel    string
	entry  format.Skill
	files  []safeFile
	action string
}

// ImportResult is the applied plan.
type ImportResult struct {
	Plan           ImportPlan
	Copied         int
	Identical      int
	Conflicts      int
	Excluded       int
	SkillsAdded    int
	MCP            []string
	MCPVars        []string
	Cleanup        []string
	CleanupCommit  bool
	PushWarning    string
	Agents         int
	Entries        int
	Warnings       []materialize.Warning
	MaterializeErr error
}

// PlanImport discovers the source and computes every action without writing.
func PlanImport(r gitx.Runner, opts ImportOptions) (ImportPlan, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return ImportPlan{}, err
	}
	from := opts.From
	if from == "" {
		from = "repo"
	}
	as := opts.As
	if as == "" {
		as = "knowledge"
	}
	if from != "repo" && from != "path" {
		return ImportPlan{}, invalidValue("--from", from)
	}
	if as != "knowledge" && as != "documents" && as != "tools" {
		return ImportPlan{}, invalidValue("--as", as)
	}

	switch from {
	case "repo":
		if as != "knowledge" {
			return ImportPlan{}, failure.New(failure.CodeCLIFlagConflict, "error.cli.flag_conflict", nil)
		}
		return planRepoImport(r, root, opts)
	default:
		return planPathImport(r, root, opts, as)
	}
}

func planRepoImport(r gitx.Runner, root string, opts ImportOptions) (ImportPlan, error) {
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return ImportPlan{}, err
	}
	name := opts.Source
	found := false
	for _, repo := range manifest.Repos {
		if repo.Name == name {
			found = true
			break
		}
	}
	if !found {
		return ImportPlan{}, repoNotFound(name)
	}
	repoDir := filepath.Join(root, "repos", name)
	if info, err := os.Stat(repoDir); err != nil || !info.IsDir() {
		return ImportPlan{}, failure.New(failure.CodeRepoMissing, "error.repo.missing", map[string]string{"name": name})
	}
	importedRoot := filepath.Join(loom, "knowledge", "main", "context", "imported", name)
	if _, err := os.Stat(importedRoot); err == nil {
		return ImportPlan{}, importExists(importedRoot)
	}

	st, err := loadState(root)
	if err != nil {
		return ImportPlan{}, err
	}
	excluded := excludedMaterializations(st, name)

	plan := ImportPlan{SourceName: name}
	planMCPFiles(&plan, repoDir, loom, importedRoot, name)
	for _, candidate := range importRepoCandidates {
		abs := filepath.Join(repoDir, filepath.FromSlash(candidate))
		info, err := os.Lstat(abs)
		if err != nil {
			continue
		}
		if err := planRepoCandidate(r, &plan, repoDir, candidate, abs, info, importedRoot, excluded); err != nil {
			return ImportPlan{}, err
		}
	}
	planFinalizeCleanup(&plan, repoDir, r)
	finalizePlan(&plan)
	return plan, nil
}

func planRepoCandidate(
	r gitx.Runner,
	plan *ImportPlan,
	repoDir, rel, abs string,
	info os.FileInfo,
	importedRoot string,
	excluded map[string]bool,
) error {
	if linkfs.IsLink(info) {
		plan.Warnings = append(plan.Warnings, importWarning(WImportLinkSkipped, rel))
		return nil
	}
	if info.IsDir() {
		if skillRoot, id, ok := repoSkillDir(rel, abs); ok {
			return planSkillDir(plan, rel, skillRoot, id, importedRoot)
		}
		return filepath.WalkDir(abs, func(p string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			childRel, err := filepath.Rel(repoDir, p)
			if err != nil {
				return err
			}
			childRel = filepath.ToSlash(childRel)
			if entry.IsDir() {
				if excluded[childRel] || entry.Name() == ".git" {
					return filepath.SkipDir
				}
				if skillRoot, id, ok := repoSkillDir(childRel, p); ok {
					if err := planSkillDir(plan, childRel, skillRoot, id, importedRoot); err != nil {
						return err
					}
					return filepath.SkipDir
				}
				return nil
			}
			if excluded[childRel] {
				return nil
			}
			return addRepoFile(plan, repoDir, p, childRel, importedRoot)
		})
	}
	if excluded[rel] {
		return nil
	}
	return addRepoFile(plan, repoDir, abs, rel, importedRoot)
}

func addRepoFile(plan *ImportPlan, repoDir, abs, rel, importedRoot string) error {
	base := path.Base(rel)
	if base == ".mcp.json" {
		return nil
	}
	file, ok, warning := safeImportFile(abs, rel, "")
	if warning != nil {
		plan.Warnings = append(plan.Warnings, *warning)
		return nil
	}
	if !ok {
		return nil
	}
	if strings.EqualFold(base, "opencode.jsonc") {
		normalized, err := mcp.NormalizeJSONC(file.data)
		if err != nil || !json.Valid(normalized) {
			plan.Warnings = append(plan.Warnings, importWarning(WImportJSONCInvalid, rel))
			return nil
		}
		file.data = normalized
		file.hash = hashBytes(normalized)
	}
	file = sanitizeOpenCode(file)
	target := filepath.Join(importedRoot, filepath.FromSlash(rel))
	plan.files = append(plan.files, importFile{source: file.source, target: target, rel: rel, hash: file.hash, data: file.data})
	plan.Entries = append(plan.Entries, ImportEntry{
		Source: rel, Target: projectRel(target), Action: ImportCopy,
	})
	plan.Cleanup = append(plan.Cleanup, rel)
	return nil
}

func planSkillDir(plan *ImportPlan, rel, abs, dirID, importedRoot string) error {
	files, warnings := collectSafeTree(abs)
	plan.Warnings = append(plan.Warnings, warnings...)
	valid := false
	id := dirID
	for _, file := range files {
		if file.rel == "SKILL.md" {
			name, err := readSkillName(abs)
			if err == nil && format.SafeName(name) {
				id = name
				valid = true
			}
		}
	}
	if !valid {
		plan.Warnings = append(plan.Warnings, importWarning(WImportSkillInvalid, rel))
		for _, file := range files {
			target := filepath.Join(importedRoot, filepath.FromSlash(rel), filepath.FromSlash(file.rel))
			plan.files = append(plan.files, importFile{source: file.source, target: target, rel: path.Join(rel, file.rel), hash: file.hash})
			plan.Entries = append(plan.Entries, ImportEntry{Source: path.Join(rel, file.rel), Target: projectRel(target), Action: ImportConflict})
		}
		return nil
	}
	plan.Skills = append(plan.Skills, importSkill{
		id:     id,
		rel:    rel,
		entry:  format.Skill{Source: "import", Repo: plan.SourceName, Path: rel},
		files:  files,
		action: ImportSkill,
	})
	for _, file := range files {
		plan.Cleanup = append(plan.Cleanup, path.Join(rel, file.rel))
	}
	plan.Entries = append(plan.Entries, ImportEntry{Source: rel, Target: "skills/" + id, Action: ImportSkill})
	return nil
}

func planPathImport(r gitx.Runner, root string, opts ImportOptions, as string) (ImportPlan, error) {
	source, err := filepath.Abs(opts.Source)
	if err != nil {
		return ImportPlan{}, importSource(opts.Source)
	}
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		return ImportPlan{}, importSource(opts.Source)
	}
	loom := filepath.Join(root, "loom")
	sourceName := filepath.Base(source)
	if !format.SafeName(sourceName) {
		return ImportPlan{}, importSource(opts.Source)
	}
	if insideAny(source, root) {
		return ImportPlan{}, importSource(opts.Source)
	}

	plan := ImportPlan{SourceName: sourceName}
	if as != "knowledge" {
		targetRoot := filepath.Join(loom, as, sourceName)
		if _, err := os.Stat(targetRoot); err == nil {
			return ImportPlan{}, importExists(targetRoot)
		}
		files, warnings := collectSafeTree(source)
		plan.Warnings = append(plan.Warnings, warnings...)
		for _, file := range files {
			file, ok, filterWarning := filterImportFile(file)
			if filterWarning != nil {
				plan.Warnings = append(plan.Warnings, *filterWarning)
			}
			if !ok {
				continue
			}
			target := filepath.Join(targetRoot, filepath.FromSlash(file.rel))
			plan.files = append(plan.files, importFile{source: file.source, target: target, rel: file.rel, hash: file.hash, data: file.data})
			plan.Entries = append(plan.Entries, ImportEntry{Source: file.rel, Target: projectRel(target), Action: ImportCopy})
		}
		finalizePlan(&plan)
		return plan, nil
	}

	importedRoot := filepath.Join(loom, "knowledge", "main", "context", "imported", sourceName)
	planMCPFiles(&plan, source, loom, importedRoot, sourceName)
	if !isV0Knowledge(source) {
		if _, err := os.Stat(importedRoot); err == nil {
			return ImportPlan{}, importExists(importedRoot)
		}
		files, warnings := collectSafeTree(source)
		plan.Warnings = append(plan.Warnings, warnings...)
		for _, file := range files {
			file, ok, filterWarning := filterImportFile(file)
			if filterWarning != nil {
				plan.Warnings = append(plan.Warnings, *filterWarning)
			}
			if !ok {
				continue
			}
			target := filepath.Join(importedRoot, filepath.FromSlash(file.rel))
			plan.files = append(plan.files, importFile{source: file.source, target: target, rel: file.rel, hash: file.hash, data: file.data})
			plan.Entries = append(plan.Entries, ImportEntry{Source: file.rel, Target: projectRel(target), Action: ImportCopy})
		}
		finalizePlan(&plan)
		return plan, nil
	}

	if _, err := os.Stat(importedRoot); err == nil {
		return ImportPlan{}, importExists(importedRoot)
	}
	files, warnings := collectSafeTree(source)
	plan.Warnings = append(plan.Warnings, warnings...)
	for _, file := range files {
		file, ok, filterWarning := filterImportFile(file)
		if filterWarning != nil {
			plan.Warnings = append(plan.Warnings, *filterWarning)
		}
		if !ok || strings.HasPrefix(file.rel, "skills/") {
			continue
		}
		target, action, warning := pathImportTarget(loom, sourceName, file.rel)
		if warning != nil {
			plan.Warnings = append(plan.Warnings, *warning)
		}
		if action == "" {
			continue
		}
		if action == ImportCopy {
			resolved, resolvedAction := resolveImportTarget(loom, sourceName, file.source, file.rel, target, file.hash)
			target = resolved
			action = resolvedAction
		}
		if action == ImportSkipIdentical {
			plan.Entries = append(plan.Entries, ImportEntry{Source: file.rel, Target: projectRel(target), Action: action})
			continue
		}
		plan.files = append(plan.files, importFile{source: file.source, target: target, rel: file.rel, hash: file.hash, data: file.data})
		plan.Entries = append(plan.Entries, ImportEntry{Source: file.rel, Target: projectRel(target), Action: action})
	}
	if skills, err := planPathSkills(&plan, source, sourceName, loom); err != nil || skills {
		if err != nil {
			return ImportPlan{}, err
		}
	}
	finalizePlan(&plan)
	return plan, nil
}

func planPathSkills(plan *ImportPlan, source, sourceName, loom string) (bool, error) {
	dir := filepath.Join(source, "skills")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		abs := filepath.Join(dir, entry.Name())
		if _, err := os.Stat(filepath.Join(abs, "SKILL.md")); err != nil {
			continue
		}
		files, warnings := collectSafeTree(abs)
		plan.Warnings = append(plan.Warnings, warnings...)
		name, err := readSkillName(abs)
		if err != nil || !format.SafeName(name) {
			plan.Warnings = append(plan.Warnings, importWarning(WImportSkillInvalid, "skills/"+entry.Name()))
			for _, file := range files {
				target := filepath.Join(loom, "knowledge", "main", "context", "imported", plan.SourceName, "skills", entry.Name(), filepath.FromSlash(file.rel))
				plan.files = append(plan.files, importFile{source: file.source, target: target, rel: path.Join("skills", entry.Name(), file.rel), hash: file.hash})
				plan.Entries = append(plan.Entries, ImportEntry{Source: path.Join("skills", entry.Name(), file.rel), Target: projectRel(target), Action: ImportConflict})
			}
			continue
		}
		plan.Skills = append(plan.Skills, importSkill{
			id:     name,
			rel:    "skills/" + entry.Name(),
			entry:  format.Skill{Source: "import", Path: path.Join("skills", entry.Name())},
			files:  files,
			action: ImportSkill,
		})
		for _, file := range files {
			plan.Cleanup = append(plan.Cleanup, path.Join("skills", entry.Name(), file.rel))
		}
		plan.Entries = append(plan.Entries, ImportEntry{Source: "skills/" + entry.Name(), Target: "skills/" + name, Action: ImportSkill})
	}
	return true, nil
}

// pathImportTarget maps one v0.0.0 relative path.
func pathImportTarget(loom, sourceName, rel string) (target, action string, warning *materialize.Warning) {
	clean := path.Clean(rel)
	if clean == "AGENTS.md" {
		return filepath.Join(loom, "knowledge", "main", "AGENTS.md"), ImportCopy, nil
	}
	legacy := map[string]bool{
		"adapters/opencode/opencode.json": true,
		"adapters/claude/CLAUDE.md":       true,
	}
	if legacy[clean] {
		w := importWarning(WImportLegacyAdapter, clean)
		return filepath.Join(loom, "knowledge", "main", "context", "imported", sourceName, filepath.FromSlash(clean)), ImportConflict, &w
	}
	for _, prefix := range []string{"context/", "commands/", "agents/", "templates/", "adapters/claude/", "adapters/opencode/"} {
		if strings.HasPrefix(clean, prefix) {
			return filepath.Join(loom, "knowledge", "main", filepath.FromSlash(clean)), ImportCopy, nil
		}
	}
	return filepath.Join(loom, "knowledge", "main", "context", "imported", sourceName, filepath.FromSlash(clean)), ImportCopy, nil
}

// resolveImportTarget applies never-overwrite and the template AGENTS rule.
func resolveImportTarget(loom, sourceName, source, rel, target, hash string) (string, string) {
	data, err := os.ReadFile(target)
	if err != nil {
		return target, ImportCopy
	}
	if hash == hashBytes(data) {
		return target, ImportSkipIdentical
	}
	if filepath.Base(target) == "AGENTS.md" && string(data) == agentsBase {
		return target, ImportCopy
	}
	conflict := filepath.Join(loom, "knowledge", "main", "context", "imported", sourceName, filepath.FromSlash(rel))
	return conflict, ImportConflict
}

func planFinalizeCleanup(plan *ImportPlan, repoDir string, r gitx.Runner) {
	if repoDir == "" || r == nil {
		return
	}
	var keep []string
	for _, rel := range plan.Cleanup {
		if trackedUnmodified(r, repoDir, rel) {
			keep = append(keep, rel)
		}
	}
	plan.Cleanup = keep
}

func trackedUnmodified(r gitx.Runner, dir, rel string) bool {
	ctx := context.Background()
	if _, err := r.Run(ctx, dir, gitx.Opts{}, "--literal-pathspecs", "ls-files", "--error-unmatch", "--", rel); err != nil {
		return false
	}
	res, err := r.Run(ctx, dir, gitx.Opts{}, "--literal-pathspecs", "status", "--porcelain", "--", rel)
	return err == nil && strings.TrimSpace(res.Stdout) == ""
}

func finalizePlan(plan *ImportPlan) {
	sort.SliceStable(plan.Entries, func(i, j int) bool { return plan.Entries[i].Source < plan.Entries[j].Source })
	plan.Warnings = dedupeWarnings(plan.Warnings)
	if len(plan.Entries) == 0 && len(plan.Skills) == 0 {
		plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WImportNothing})
	}
}

// dedupeWarnings removes identical findings, so a file reached by two planning
// paths is reported once.
func dedupeWarnings(warnings []materialize.Warning) []materialize.Warning {
	seen := map[string]bool{}
	out := warnings[:0]
	for _, warning := range warnings {
		keys := make([]string, 0, len(warning.Params))
		for key := range warning.Params {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		id := warning.Code
		for _, key := range keys {
			id += "\x00" + key + "=" + warning.Params[key]
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, warning)
	}
	return out
}

func excludedMaterializations(st format.State, repo string) map[string]bool {
	excluded := map[string]bool{".trama-loomref.json": true}
	prefix := "repos/" + repo + "/"
	for _, entry := range st.Materialized {
		if strings.HasPrefix(entry.Target, prefix) {
			excluded[strings.TrimPrefix(entry.Target, prefix)] = true
		}
	}
	return excluded
}

func repoSkillDir(rel, abs string) (skillRoot, id string, ok bool) {
	for _, prefix := range []string{".claude/skills/", ".opencode/skills/", ".opencode/skill/", ".agents/skills/"} {
		if strings.HasPrefix(rel, prefix) {
			rest := strings.TrimPrefix(rel, prefix)
			if rest == "" || strings.Contains(rest, "/") {
				return "", "", false
			}
			return abs, rest, true
		}
	}
	return "", "", false
}

type safeFile struct {
	source string
	rel    string
	hash   string
	data   []byte
}

func collectSafeTree(root string) ([]safeFile, []materialize.Warning) {
	var files []safeFile
	var warnings []materialize.Warning
	_ = filepath.WalkDir(root, func(p string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		file, ok, warning := safeImportFile(p, filepath.ToSlash(rel), "")
		if warning != nil {
			warnings = append(warnings, *warning)
			return nil
		}
		if ok {
			files = append(files, file)
		}
		return nil
	})
	sort.SliceStable(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, warnings
}

func safeImportFile(abs, rel, _ string) (safeFile, bool, *materialize.Warning) {
	info, err := os.Lstat(abs)
	if err != nil {
		return safeFile{}, false, nil
	}
	if linkfs.IsLink(info) {
		w := importWarning(WImportLinkSkipped, rel)
		return safeFile{}, false, &w
	}
	if !info.Mode().IsRegular() {
		return safeFile{}, false, nil
	}
	if isImportSecret(rel) {
		w := importWarning(WImportSecretSkipped, rel)
		return safeFile{}, false, &w
	}
	if info.Size() > importMaxSize {
		w := importWarning(WImportTooLarge, rel)
		return safeFile{}, false, &w
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return safeFile{}, false, nil
	}
	return safeFile{source: abs, rel: rel, hash: hashBytes(data), data: data}, true, nil
}

func isImportSecret(rel string) bool {
	base := path.Base(rel)
	for _, pattern := range importSecretPatterns {
		if match, _ := path.Match(pattern, base); match {
			return true
		}
	}
	return false
}

// filterImportFile drops the raw .mcp.json and normalizes an opencode.jsonc
// before applying the same rules as opencode.json. An unparseable JSONC file is
// skipped with W_IMPORT_JSONC_INVALID.
func filterImportFile(file safeFile) (safeFile, bool, *materialize.Warning) {
	base := path.Base(file.rel)
	if base == ".mcp.json" {
		return file, false, nil
	}
	if strings.EqualFold(base, "opencode.jsonc") {
		normalized, err := mcp.NormalizeJSONC(file.data)
		if err != nil || !json.Valid(normalized) {
			w := importWarning(WImportJSONCInvalid, file.rel)
			return file, false, &w
		}
		file.data = normalized
		file.hash = hashBytes(normalized)
	}
	return sanitizeOpenCode(file), true, nil
}

// sanitizeOpenCode strips the mcp section of an imported opencode.json or
// opencode.jsonc, so no literal value from it reaches the loom through the
// copied file.
func sanitizeOpenCode(file safeFile) safeFile {
	base := path.Base(file.rel)
	if !strings.EqualFold(base, "opencode.json") && !strings.EqualFold(base, "opencode.jsonc") {
		return file
	}
	out, had, err := mcp.StripOpenCodeMCP(file.data)
	if err != nil || !had {
		return file
	}
	file.data = out
	file.hash = hashBytes(out)
	return file
}

func hashBytes(data []byte) string {
	return linkfs.HashBytes(data)
}

func importWarning(code, p string) materialize.Warning {
	return materialize.Warning{Code: code, Params: map[string]string{"path": p}}
}

func projectRel(target string) string {
	return filepath.ToSlash(target)
}

// importLedger accumulates the entries of one knowledge :import.
type importLedger struct {
	loom   string
	value  ledger.Ledger
	source string
	from   string
	at     string
}

func newImportLedger(loom string, opts ImportOptions) (*importLedger, error) {
	value, err := ledger.Load(loom)
	if err != nil {
		return nil, err
	}
	from := opts.From
	if from == "" {
		from = "repo"
	}
	at := time.Now().UTC()
	if opts.Now != 0 {
		at = time.Unix(opts.Now, 0).UTC()
	}
	return &importLedger{
		loom: loom, value: value, source: opts.Source, from: from,
		at: at.Format(time.RFC3339),
	}, nil
}

func (l *importLedger) add(target, kind, sha string) {
	rel, err := filepath.Rel(l.loom, target)
	if err != nil {
		return
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
		return
	}
	l.value.Upsert(ledger.Entry{
		Path: rel, Source: l.source, From: l.from, Kind: kind,
		SHA256: sha, ImportedAt: l.at, Trama: version.Version, Status: ledger.Pending,
	})
}

func (l *importLedger) count() int { return len(l.value.Entries) }

func (l *importLedger) save() error { return ledger.Save(l.loom, l.value) }

// kind classifies a written loom path by where it landed.
func (l *importLedger) kind(target string) string {
	rel, err := filepath.Rel(l.loom, target)
	if err != nil {
		return ledger.KindImported
	}
	rel = filepath.ToSlash(rel)
	switch {
	case strings.HasPrefix(rel, "knowledge/main/context/imported/"):
		return ledger.KindImported
	case strings.HasPrefix(rel, "skills/"):
		return ledger.KindSkill
	case strings.HasPrefix(rel, "knowledge/main/mcp/"):
		return ledger.KindMCP
	case strings.HasPrefix(rel, "documents/"):
		return ledger.KindDocuments
	case strings.HasPrefix(rel, "tools/"):
		return ledger.KindTools
	default:
		return ledger.KindStructural
	}
}

func isV0Knowledge(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		return false
	}
	for _, name := range []string{"context", "commands", "agents", "skills", "adapters"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func insideAny(path, parent string) bool {
	path, err1 := filepath.Abs(path)
	parent, err2 := filepath.Abs(parent)
	if err1 != nil || err2 != nil {
		return true
	}
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func importExists(path string) *failure.Error {
	return failure.New(failure.CodeImportExists, "error.import.exists", map[string]string{"path": path})
}

func importSource(path string) *failure.Error {
	return failure.New(failure.CodeImportSource, "error.import.source", map[string]string{"path": path})
}

// ApplyImport plans and writes the import.
func ApplyImport(r gitx.Runner, opts ImportOptions) (ImportResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return ImportResult{}, err
	}
	plan, err := PlanImport(r, opts)
	if err != nil {
		return ImportResult{}, err
	}
	result := ImportResult{Plan: plan, Warnings: plan.Warnings}
	result.MCP = append([]string(nil), plan.MCPs...)
	result.MCPVars = append([]string(nil), plan.MCPVars...)
	if opts.DryRun {
		return result, nil
	}

	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return result, err
	}
	records, err := newImportLedger(loom, opts)
	if err != nil {
		return result, err
	}
	knowledge, err := loadKnowledge(root)
	if err != nil {
		return result, err
	}
	if manifest.Skills == nil {
		manifest.Skills = map[string]format.Skill{}
	}

	for _, file := range plan.files {
		data := file.data
		if data == nil {
			var err error
			data, err = os.ReadFile(file.source)
			if err != nil {
				return result, err
			}
		}
		if err := writeImport(file.target, data); err != nil {
			return result, err
		}
		records.add(file.target, records.kind(file.target), hashBytes(data))
		result.Copied++
	}
	if err := writeMCPFiles(plan, &result, records); err != nil {
		return result, err
	}
	for _, entry := range plan.Entries {
		switch entry.Action {
		case ImportSkipIdentical:
			result.Identical++
		case ImportConflict:
			result.Conflicts++
			result.Warnings = append(result.Warnings, importWarning(WImportConflict, entry.Source))
		case ImportExcluded:
			result.Excluded++
		}
	}

	for _, skill := range plan.Skills {
		targetRoot := filepath.Join(loom, "skills", skill.id)
		if info, err := os.Lstat(targetRoot); err == nil && info.IsDir() {
			if sameTree(skill.files, targetRoot) {
				result.Identical++
				continue
			}
			imported := filepath.Join(loom, "knowledge", "main", "context", "imported", plan.SourceName, filepath.FromSlash(skill.rel))
			for _, file := range skill.files {
				data, err := os.ReadFile(file.source)
				if err != nil {
					return result, err
				}
				if err := writeImport(filepath.Join(imported, filepath.FromSlash(file.rel)), data); err != nil {
					return result, err
				}
				records.add(filepath.Join(imported, filepath.FromSlash(file.rel)), ledger.KindImported, hashBytes(data))
				result.Copied++
			}
			result.Conflicts++
			result.Warnings = append(result.Warnings, importWarning(WImportConflict, skill.rel))
			continue
		}
		for _, file := range skill.files {
			data, err := os.ReadFile(file.source)
			if err != nil {
				return result, err
			}
			target := filepath.Join(targetRoot, filepath.FromSlash(file.rel))
			if err := writeImport(target, data); err != nil {
				return result, err
			}
			records.add(target, ledger.KindSkill, hashBytes(data))
		}
		manifest.Skills[skill.id] = skill.entry
		if !selectsAll(knowledge.Skills) && !containsString(knowledge.Skills, skill.id) {
			knowledge.Skills = append(knowledge.Skills, skill.id)
		}
		result.SkillsAdded++
	}

	if err := manifest.ValidateWith(opts.URLPolicy); err != nil {
		return result, err
	}
	if err := knowledge.Validate(); err != nil {
		return result, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return result, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "knowledge", "main", "knowledge.json"), knowledge); err != nil {
		return result, err
	}
	if records.count() > 0 {
		if err := records.save(); err != nil {
			return result, err
		}
	}

	if opts.From == "repo" && len(plan.Cleanup) > 0 {
		if err := applyCleanup(r, root, opts, &result); err != nil {
			return result, err
		}
	}

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:                 root,
		Missing:              MissingAbort,
		URLPolicy:            opts.URLPolicy,
		SkipMissing:          true,
		TolerateMissingRepos: true,
	})
	if err != nil {
		result.MaterializeErr = err
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = append(result.Warnings, linked.Warnings...)
	return result, nil
}

func applyCleanup(r gitx.Runner, root string, opts ImportOptions, result *ImportResult) error {
	clean := opts.Clean
	if clean == "" {
		clean = "ask"
	}
	plan := result.Plan
	repoDir := filepath.Join(root, "repos", plan.SourceName)
	switch clean {
	case "no":
		return nil
	case "ask":
		if !opts.Interactive || opts.Confirm == nil {
			result.Warnings = append(result.Warnings, materialize.Warning{Code: WImportCleanupSkipped})
			return nil
		}
		ok, err := opts.Confirm(plan.Cleanup)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
	case "yes":
	default:
		return invalidValue("--clean", clean)
	}
	g := guard.New(r, repoDir)
	g.AllowPrompt(opts.Interactive)
	g.SetURLPolicy(opts.URLPolicy)
	removed, pushed, reason, err := g.RemoveImported(plan.Cleanup)
	if err != nil {
		return err
	}
	if removed {
		result.CleanupCommit = true
	}
	if !pushed && reason != "" {
		result.PushWarning = reason
	}
	result.Cleanup = plan.Cleanup
	return nil
}

func writeImport(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return store.WriteRaw(target, data)
}

func sameTree(files []safeFile, dir string) bool {
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file.rel)))
		if err != nil || hashBytes(data) != file.hash {
			return false
		}
	}
	return true
}
