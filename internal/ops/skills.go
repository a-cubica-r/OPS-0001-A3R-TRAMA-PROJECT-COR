package ops

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/canonical"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// SkillAddOptions are the inputs of skill :add.
type SkillAddOptions struct {
	Root        string
	Origin      string
	From        string
	Path        string
	Ref         string
	Interactive bool
	URLPolicy   urlnorm.Policy
}

// SkillAddResult reports the added id, warnings and re-materialization.
type SkillAddResult struct {
	ID       string
	Warnings []materialize.Warning
	Agents   int
	Entries  int
}

// SkillRemoveResult reports the removal.
type SkillRemoveResult struct {
	ID       string
	Warnings []materialize.Warning
}

// SkillUpdateOptions are the inputs of skill :update.
type SkillUpdateOptions struct {
	Root        string
	ID          string
	Ref         string
	Interactive bool
	URLPolicy   urlnorm.Policy
}

// SkillUpdateResult reports the refreshed id, its commits and the relink.
type SkillUpdateResult struct {
	ID        string
	Source    string
	OldCommit string
	NewCommit string
	Ref       string
	Changed   bool
	Pinned    bool
	UpToDate  bool
	Warnings  []materialize.Warning
	Agents    int
	Entries   int
}

// SkillStatus is one row of skill :list.
type SkillStatus struct {
	ID       string
	Source   string
	Ref      string
	Selected bool
	Agents   []string
}

var skillScriptExtensions = map[string]bool{
	".sh": true, ".ps1": true, ".py": true, ".js": true, ".bat": true, ".cmd": true,
}

// AddSkill copies one skill into the pool, records its origin and re-materializes.
func AddSkill(r gitx.Runner, opts SkillAddOptions) (SkillAddResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return SkillAddResult{}, err
	}
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return SkillAddResult{}, err
	}
	from := opts.From
	if from == "" {
		from = "git"
	}

	stagingRoot := ""
	var entry format.Skill
	var skipped []string
	var scripts []string
	cleanup := func() {}
	if from == "git" {
		normalized, err := urlnorm.NormalizeWith(opts.Origin, opts.URLPolicy)
		if err != nil {
			return SkillAddResult{}, err
		}
		_ = normalized
		if opts.Path != "" && !safeRelative(opts.Path) {
			return SkillAddResult{}, skillSource(opts.Origin)
		}
		tmp, err := os.MkdirTemp(filepath.Join(root, ".trama"), "skill-*")
		if err != nil {
			return SkillAddResult{}, err
		}
		cleanup = func() { _ = os.RemoveAll(tmp) }
		defer cleanup()

		if _, err := r.Run(context.Background(), root, gitx.Opts{Network: true, Interactive: opts.Interactive},
			"clone", "--no-checkout", "--", opts.Origin, tmp); err != nil {
			return SkillAddResult{}, err
		}
		ref := opts.Ref
		if ref == "" {
			ref = "HEAD"
		}
		res, err := r.Run(context.Background(), tmp, gitx.Opts{}, "rev-parse", "--verify", ref+"^{commit}")
		if err != nil {
			return SkillAddResult{}, err
		}
		commit := strings.TrimSpace(res.Stdout)
		args := []string{"archive", "--format=tar", commit}
		if opts.Path != "" {
			args = append(args, "--", opts.Path)
		}
		res, err = r.Run(context.Background(), tmp, gitx.Opts{}, args...)
		if err != nil {
			return SkillAddResult{}, skillInvalid(path.Join(opts.Origin, opts.Path))
		}
		stagingRoot = filepath.Join(tmp, "tree")
		if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
			return SkillAddResult{}, err
		}
		var extractSkipped []string
		extractSkipped, err = extractTar([]byte(res.Stdout), stagingRoot)
		if err != nil {
			return SkillAddResult{}, err
		}
		skipped = append(skipped, extractSkipped...)
		if opts.Path != "" {
			stagingRoot = filepath.Join(stagingRoot, filepath.FromSlash(opts.Path))
		}
		entry = format.Skill{Source: "git", URL: opts.Origin, Path: opts.Path, Ref: opts.Ref, Commit: commit}
	} else if from == "path" {
		origin, err := filepath.Abs(opts.Origin)
		if err != nil {
			return SkillAddResult{}, err
		}
		info, err := os.Stat(origin)
		if err != nil || !info.IsDir() {
			return SkillAddResult{}, skillSource(opts.Origin)
		}
		stagingRoot = origin
		if opts.Path != "" {
			if !safeRelative(opts.Path) {
				return SkillAddResult{}, skillSource(opts.Origin)
			}
			stagingRoot = filepath.Join(origin, filepath.FromSlash(opts.Path))
		}
		entry = format.Skill{Source: "path", Path: stagingRoot}
	} else {
		return SkillAddResult{}, invalidValue("--from", from)
	}

	name, err := readSkillName(stagingRoot)
	if err != nil {
		return SkillAddResult{}, skillInvalid(stagingRoot)
	}
	if !format.SafeName(name) {
		return SkillAddResult{}, skillInvalid(stagingRoot)
	}
	if _, exists := manifest.Skills[name]; exists {
		return SkillAddResult{}, skillExists(name)
	}
	target := filepath.Join(loom, "skills", name)
	if _, err := os.Lstat(target); err == nil {
		return SkillAddResult{}, skillExists(name)
	}

	var copySkipped []string
	copySkipped, err = copySkillTree(stagingRoot, target)
	if err != nil {
		return SkillAddResult{}, err
	}
	skipped = append(skipped, copySkipped...)
	scripts, err = collectScripts(target)
	if err != nil {
		return SkillAddResult{}, err
	}

	if manifest.Skills == nil {
		manifest.Skills = map[string]format.Skill{}
	}
	manifest.Skills[name] = entry
	if err := manifest.ValidateWith(opts.URLPolicy); err != nil {
		return SkillAddResult{}, err
	}
	knowledge, err := loadKnowledge(root)
	if err != nil {
		return SkillAddResult{}, err
	}
	if !selectsAll(knowledge.Skills) && !containsString(knowledge.Skills, name) {
		knowledge.Skills = append(knowledge.Skills, name)
	}
	if err := knowledge.Validate(); err != nil {
		return SkillAddResult{}, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return SkillAddResult{}, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "knowledge", "main", "knowledge.json"), knowledge); err != nil {
		return SkillAddResult{}, err
	}

	result := SkillAddResult{ID: name}
	if from == "path" {
		result.Warnings = append(result.Warnings, materialize.Warning{
			Code: materialize.WSkillLocalSource, Params: map[string]string{"skill": name},
		})
	}
	for _, file := range skipped {
		result.Warnings = append(result.Warnings, materialize.Warning{
			Code: materialize.WSkillLinkSkipped, Params: map[string]string{"path": file},
		})
	}
	if len(scripts) > 0 {
		result.Warnings = append(result.Warnings, materialize.Warning{
			Code: materialize.WSkillScripts, Params: map[string]string{"files": strings.Join(scripts, ", ")},
		})
	}

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:                 root,
		Missing:              MissingAbort,
		URLPolicy:            opts.URLPolicy,
		SkipMissing:          true,
		TolerateMissingRepos: true,
	})
	if err != nil {
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = append(result.Warnings, linked.Warnings...)
	return result, nil
}

// UpdateSkill brings a skill back from its recorded origin and re-materializes
// it. A git ref that was a commit stays pinned; a branch or tag is resolved
// again. Nothing is written to the loom unless the content changes.
func UpdateSkill(r gitx.Runner, opts SkillUpdateOptions) (SkillUpdateResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return SkillUpdateResult{}, err
	}
	manifest, loom, err := loadManifest(root, opts.URLPolicy)
	if err != nil {
		return SkillUpdateResult{}, err
	}
	entry, ok := manifest.Skills[opts.ID]
	if !ok {
		return SkillUpdateResult{}, failure.New(failure.CodeSkillMissing, "error.skill.missing",
			map[string]string{"skill": opts.ID})
	}

	result := SkillUpdateResult{ID: opts.ID, OldCommit: entry.Commit, Source: entry.URL}
	if entry.Source == "path" {
		result.Source = entry.Path
	}
	var staging string
	var skipped []string
	var scripts []string
	if entry.Source == "git" {
		if entry.URL == "" {
			return result, skillSource(opts.ID)
		}
		tmp, err := os.MkdirTemp(filepath.Join(root, ".trama"), "skill-update-*")
		if err != nil {
			return result, err
		}
		defer func() { _ = os.RemoveAll(tmp) }()

		if _, err := r.Run(context.Background(), root, gitx.Opts{Network: true, Interactive: opts.Interactive},
			"clone", "--no-checkout", "--", entry.URL, tmp); err != nil {
			return result, skillSource(entry.URL)
		}
		ref := opts.Ref
		explicit := opts.Ref != ""
		if !explicit {
			ref = entry.Ref
			switch {
			case ref == "":
				ref = "HEAD"
			case isFullSHA(ref):
				result.Pinned = true
				result.UpToDate = true
				result.NewCommit = entry.Commit
				result.Ref = entry.Ref
				return result, nil
			}
		}
		res, err := r.Run(context.Background(), tmp, gitx.Opts{}, "rev-parse", "--verify", ref+"^{commit}")
		if err != nil {
			return result, skillSource(entry.URL + "@" + ref)
		}
		commit := strings.TrimSpace(res.Stdout)
		result.NewCommit = commit
		result.Ref = entry.Ref
		if explicit {
			result.Ref = opts.Ref
		}
		if commit == entry.Commit && result.Ref == entry.Ref {
			result.UpToDate = true
			return result, nil
		}

		args := []string{"archive", "--format=tar", commit}
		if entry.Path != "" {
			args = append(args, "--", entry.Path)
		}
		res, err = r.Run(context.Background(), tmp, gitx.Opts{}, args...)
		if err != nil {
			return result, skillInvalid(path.Join(entry.URL, entry.Path))
		}
		tree := filepath.Join(tmp, "tree")
		if err := os.MkdirAll(tree, 0o755); err != nil {
			return result, err
		}
		extractSkipped, err := extractTar([]byte(res.Stdout), tree)
		if err != nil {
			return result, err
		}
		skipped = append(skipped, extractSkipped...)
		staging = tree
		if entry.Path != "" {
			staging = filepath.Join(tree, filepath.FromSlash(entry.Path))
		}
		entry.Ref = result.Ref
		entry.Commit = commit
	} else if entry.Source == "path" {
		origin := entry.Path
		info, err := os.Stat(origin)
		if err != nil || !info.IsDir() {
			return result, skillSource(origin)
		}
		staging = origin
		result.Ref = entry.Ref
		result.NewCommit = entry.Commit
		result.Warnings = append(result.Warnings, materialize.Warning{
			Code: materialize.WSkillLocalSource, Params: map[string]string{"skill": opts.ID},
		})
		current, err := linkfs.HashTree(filepath.Join(loom, "skills", opts.ID))
		if err != nil {
			return result, err
		}
		desired, err := linkfs.HashTree(staging)
		if err != nil {
			return result, err
		}
		if current == desired {
			result.UpToDate = true
			return result, nil
		}
	} else {
		return result, skillSource(opts.ID)
	}

	if err := validateUpdatedSkill(staging, opts.ID); err != nil {
		return result, err
	}

	tmp, err := os.MkdirTemp(filepath.Join(root, ".trama"), "skill-swap-*")
	if err != nil {
		return result, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	newDir := filepath.Join(tmp, "new")
	copySkipped, err := copySkillTree(staging, newDir)
	if err != nil {
		return result, err
	}
	skipped = append(skipped, copySkipped...)
	if err := swapSkillDir(loom, opts.ID, newDir, tmp); err != nil {
		return result, err
	}
	for _, file := range skipped {
		result.Warnings = append(result.Warnings, materialize.Warning{
			Code: materialize.WSkillLinkSkipped, Params: map[string]string{"path": file},
		})
	}
	scripts, err = collectScripts(filepath.Join(loom, "skills", opts.ID))
	if err != nil {
		return result, err
	}
	if len(scripts) > 0 {
		result.Warnings = append(result.Warnings, materialize.Warning{
			Code: materialize.WSkillScripts, Params: map[string]string{"files": strings.Join(scripts, ", ")},
		})
	}

	manifest.Skills[opts.ID] = entry
	if err := manifest.ValidateWith(opts.URLPolicy); err != nil {
		return result, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return result, err
	}
	result.Changed = true

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:                 root,
		Missing:              MissingAbort,
		URLPolicy:            opts.URLPolicy,
		SkipMissing:          true,
		TolerateMissingRepos: true,
	})
	if err != nil {
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = append(result.Warnings, linked.Warnings...)
	return result, nil
}

// validateUpdatedSkill requires the refreshed copy to describe the same id.
func validateUpdatedSkill(dir, id string) error {
	name, err := readSkillName(dir)
	if err != nil || !format.SafeName(name) || name != id {
		return skillInvalid(dir)
	}
	return nil
}

// isFullSHA reports whether ref is a resolved object id.
func isFullSHA(ref string) bool {
	if len(ref) != 40 && len(ref) != 64 {
		return false
	}
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// swapSkillDir moves the prepared copy into the pool, keeping the previous copy
// aside only until the rename succeeds.
func swapSkillDir(loom, id, prepared, tmp string) error {
	parent := filepath.Join(loom, "skills")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	target := filepath.Join(parent, id)
	backup := filepath.Join(tmp, "old")
	exists := false
	if _, err := os.Lstat(target); err == nil {
		exists = true
		if err := os.Rename(target, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(prepared, target); err != nil {
		if exists {
			_ = os.Rename(backup, target)
		}
		return err
	}
	if exists {
		_ = os.RemoveAll(backup)
	}
	return nil
}

// RemoveSkill undoes the skill's materializations and removes it from the pool,
// the manifest and any explicit selection.
func RemoveSkill(r gitx.Runner, root, id string, policy urlnorm.Policy) (SkillRemoveResult, error) {
	root, err := absoluteRoot(root)
	if err != nil {
		return SkillRemoveResult{}, err
	}
	manifest, loom, err := loadManifest(root, policy)
	if err != nil {
		return SkillRemoveResult{}, err
	}
	if _, ok := manifest.Skills[id]; !ok {
		return SkillRemoveResult{}, failure.New(failure.CodeSkillMissing, "error.skill.missing",
			map[string]string{"skill": id})
	}
	st, err := loadState(root)
	if err != nil {
		return SkillRemoveResult{}, err
	}
	m := materialize.New(root, loom, r)
	warnings, err := m.UndoSkill(id, &st)
	if err != nil {
		return SkillRemoveResult{ID: id, Warnings: warnings}, err
	}
	if err := saveState(root, st); err != nil {
		return SkillRemoveResult{ID: id, Warnings: warnings}, err
	}

	target := filepath.Join(loom, "skills", id)
	if info, err := os.Lstat(target); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(target); err != nil {
				return SkillRemoveResult{ID: id, Warnings: warnings}, err
			}
		} else if err := os.RemoveAll(target); err != nil {
			return SkillRemoveResult{ID: id, Warnings: warnings}, err
		}
	}

	delete(manifest.Skills, id)
	knowledge, err := loadKnowledge(root)
	if err != nil {
		return SkillRemoveResult{ID: id, Warnings: warnings}, err
	}
	if !selectsAll(knowledge.Skills) {
		kept := knowledge.Skills[:0]
		for _, selected := range knowledge.Skills {
			if selected != id {
				kept = append(kept, selected)
			}
		}
		knowledge.Skills = kept
	}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return SkillRemoveResult{ID: id, Warnings: warnings}, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "knowledge", "main", "knowledge.json"), knowledge); err != nil {
		return SkillRemoveResult{ID: id, Warnings: warnings}, err
	}
	return SkillRemoveResult{ID: id, Warnings: warnings}, nil
}

// ListSkills reports the pool, its origin and where each skill is selected.
func ListSkills(root string, policy urlnorm.Policy) ([]SkillStatus, error) {
	root, err := absoluteRoot(root)
	if err != nil {
		return nil, err
	}
	manifest, _, err := loadManifest(root, policy)
	if err != nil {
		return nil, err
	}
	knowledge, err := loadKnowledge(root)
	if err != nil {
		return nil, err
	}
	st, err := loadState(root)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(manifest.Skills))
	for id := range manifest.Skills {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([]SkillStatus, 0, len(ids))
	for _, id := range ids {
		entry := manifest.Skills[id]
		status := SkillStatus{ID: id}
		if entry.Source == "git" {
			status.Source = entry.URL
			status.Ref = entry.Ref
			if status.Ref == "" {
				status.Ref = entry.Commit
			}
		} else {
			status.Source = entry.Path
		}
		status.Selected = selectsAll(knowledge.Skills) || containsString(knowledge.Skills, id)
		agents := map[string]bool{}
		for _, materialized := range st.Materialized {
			if strings.HasSuffix(materialized.Target, "/skills/"+id) {
				agents[materialized.Agent] = true
			}
		}
		for agent := range agents {
			status.Agents = append(status.Agents, agent)
		}
		sort.Strings(status.Agents)
		result = append(result, status)
	}
	return result, nil
}

func selectsAll(skills []string) bool {
	return len(skills) == 1 && skills[0] == "*"
}

func readSkillName(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return "", err
	}
	name, _, err := canonical.SkillMeta(data)
	if err != nil {
		return "", err
	}
	return name, nil
}

func skillInvalid(path string) *failure.Error {
	return failure.New(failure.CodeSkillInvalid, "error.skill.invalid", map[string]string{"path": path})
}

func skillExists(id string) *failure.Error {
	return failure.New(failure.CodeSkillExists, "error.skill.exists", map[string]string{"skill": id})
}

func skillSource(path string) *failure.Error {
	return failure.New(failure.CodeSkillSource, "error.skill.source", map[string]string{"path": path})
}

func safeRelative(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || strings.Contains(p, ":") {
		return false
	}
	for _, segment := range strings.Split(strings.ReplaceAll(p, "\\", "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// extractTar writes regular files and folders, skipping links and devices.
func extractTar(data []byte, dst string) ([]string, error) {
	var skipped []string
	reader := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return skipped, nil
		}
		if err != nil {
			return skipped, err
		}
		name := path.Clean(strings.ReplaceAll(header.Name, "\\", "/"))
		if name == "." || name == ".." || path.IsAbs(name) ||
			strings.HasPrefix(name, "../") || strings.Contains(name, ":") {
			return skipped, failure.New(failure.CodeSkillInvalid, "error.skill.invalid",
				map[string]string{"path": header.Name})
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return skipped, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return skipped, err
			}
			file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, header.FileInfo().Mode().Perm())
			if err != nil {
				return skipped, err
			}
			if _, err := io.Copy(file, reader); err != nil {
				_ = file.Close()
				return skipped, err
			}
			if err := file.Close(); err != nil {
				return skipped, err
			}
		case tar.TypeXGlobalHeader, tar.TypeXHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		default:
			skipped = append(skipped, name)
		}
	}
}

// copySkillTree copies regular files; links are never followed or copied.
func copySkillTree(src, dst string) ([]string, error) {
	var skipped []string
	err := filepath.WalkDir(src, func(p string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if entry.Name() == ".git" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			skipped = append(skipped, filepath.ToSlash(rel))
			if entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			skipped = append(skipped, filepath.ToSlash(rel))
			return nil
		}
		return copyRegularFile(p, target, info.Mode().Perm())
	})
	return skipped, err
}

func copyRegularFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// collectScripts lists executable files or script extensions in the pool copy.
func collectScripts(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		script := skillScriptExtensions[strings.ToLower(path.Ext(entry.Name()))] ||
			info.Mode().Perm()&0o111 != 0
		if script {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}
