package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

const skillDoc = "---\nname: alpha\ndescription: Alpha skill\n---\n# Alpha\n"

// newSkillRepo commits files and returns a bare clone plus its commit.
func newSkillRepo(t *testing.T, r gitx.Runner, files map[string]string) (bare, sha string) {
	t.Helper()
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	run(t, r, "", "init", "-b", "main", seed)
	for name, content := range files {
		write(t, seed, name, content)
	}
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "skill")
	bare = filepath.Join(base, "skill.git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main")
	sha = run(t, r, seed, "rev-parse", "HEAD")
	return bare, sha
}

func addSkill(t *testing.T, r gitx.Runner, root string, opts ops.SkillAddOptions) (ops.SkillAddResult, error) {
	t.Helper()
	opts.Root, opts.URLPolicy = root, allowFile
	return ops.AddSkill(r, opts)
}

func TestAddSkillGitDefault(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	bare, sha := newSkillRepo(t, r, map[string]string{"SKILL.md": skillDoc})

	result, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)})
	if err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	if result.ID != "alpha" {
		t.Fatalf("id = %q, want alpha", result.ID)
	}
	if got := readFile(t, filepath.Join(root, "loom", "skills", "alpha", "SKILL.md")); string(got) != skillDoc {
		t.Errorf("SKILL.md = %q", got)
	}

	manifest := readManifest(t, root)
	entry, ok := manifest.Skills["alpha"]
	if !ok {
		t.Fatal("skill not in manifest")
	}
	if entry.Source != "git" || entry.URL != fileURL(bare) || entry.Commit != sha {
		t.Errorf("manifest entry = %+v", entry)
	}
	var knowledge format.Knowledge
	if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &knowledge); err != nil {
		t.Fatal(err)
	}
	if len(knowledge.Skills) != 1 || knowledge.Skills[0] != "*" {
		t.Errorf("knowledge skills = %v, want *", knowledge.Skills)
	}
}

func TestAddSkillPathAndSubfolder(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := t.TempDir()
	write(t, source, "pack/alpha/SKILL.md", skillDoc)

	result, err := addSkill(t, r, root, ops.SkillAddOptions{
		Origin: source, From: "path", Path: "pack/alpha",
	})
	if err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	if result.ID != "alpha" {
		t.Fatalf("id = %q", result.ID)
	}
	if len(result.Warnings) == 0 || result.Warnings[0].Code != "W_SKILL_LOCAL_SOURCE" {
		t.Errorf("warnings = %+v, want W_SKILL_LOCAL_SOURCE", result.Warnings)
	}
	entry := readManifest(t, root).Skills["alpha"]
	if entry.Source != "path" || !filepath.IsAbs(entry.Path) {
		t.Errorf("manifest entry = %+v", entry)
	}
}

func TestAddSkillRefTagAndSHA(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")

	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	run(t, r, "", "init", "-b", "main", seed)
	write(t, seed, "SKILL.md", "---\nname: alpha\ndescription: v1\n---\n")
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "v1")
	sha := run(t, r, seed, "rev-parse", "HEAD")
	run(t, r, seed, "tag", "v1")
	write(t, seed, "SKILL.md", "---\nname: beta\ndescription: v2\n---\n")
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "v2")
	bare := filepath.Join(base, "skill.git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main", "--tags")

	result, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare), Ref: "v1"})
	if err != nil {
		t.Fatalf("tag AddSkill: %v", err)
	}
	if result.ID != "alpha" {
		t.Errorf("tag id = %q, want alpha", result.ID)
	}
	if _, err := ops.RemoveSkill(r, root, "alpha", allowFile); err != nil {
		t.Fatalf("RemoveSkill: %v", err)
	}
	result, err = addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare), Ref: sha})
	if err != nil {
		t.Fatalf("sha AddSkill: %v", err)
	}
	if result.ID != "alpha" {
		t.Errorf("sha id = %q, want alpha", result.ID)
	}
}

func TestAddSkillDefaultsToRemoteHead(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	bare, _ := newSkillRepo(t, r, map[string]string{"SKILL.md": skillDoc})
	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
}

func TestAddSkillValidation(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")

	cases := []struct {
		name  string
		files map[string]string
		code  string
	}{
		{"no skill", map[string]string{"README.md": "x"}, "E_SKILL_INVALID"},
		{"no description", map[string]string{"SKILL.md": "---\nname: alpha\n---\n"}, "E_SKILL_INVALID"},
		{"unsafe name", map[string]string{"SKILL.md": "---\nname: ../evil\ndescription: x\n---\n"}, "E_SKILL_INVALID"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bare, _ := newSkillRepo(t, r, tc.files)
			_, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)})
			requireFailure(t, err, tc.code, "error.skill.invalid")
		})
	}
}

func TestAddSkillExists(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	bare, _ := newSkillRepo(t, r, map[string]string{"SKILL.md": skillDoc})
	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)}); err != nil {
		t.Fatalf("first AddSkill: %v", err)
	}
	_, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)})
	requireFailure(t, err, "E_SKILL_EXISTS", "error.skill.exists")
}

func TestAddSkillSubfolderAndScripts(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	bare, _ := newSkillRepo(t, r, map[string]string{
		"pack/alpha/SKILL.md": skillDoc,
		"pack/alpha/run.sh":   "#!/bin/sh\n",
	})
	result, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare), Path: "pack/alpha"})
	if err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	var scripts bool
	for _, warning := range result.Warnings {
		if warning.Code == "W_SKILL_SCRIPTS" && strings.Contains(warning.Params["files"], "run.sh") {
			scripts = true
		}
	}
	if !scripts {
		t.Errorf("warnings = %+v, want W_SKILL_SCRIPTS", result.Warnings)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "skills", "alpha", "run.sh")); err != nil {
		t.Errorf("run.sh was not copied: %v", err)
	}
}

func TestAddSkillSkipsLinks(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := t.TempDir()
	write(t, source, "SKILL.md", skillDoc)
	if err := os.Symlink("SKILL.md", filepath.Join(source, "linked.md")); err != nil {
		t.Skip("symlinks are not available")
	}
	result, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: source, From: "path"})
	if err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "loom", "skills", "alpha", "linked.md")); !os.IsNotExist(err) {
		t.Error("the symlink was copied")
	}
	var skipped bool
	for _, warning := range result.Warnings {
		if warning.Code == "W_SKILL_LINK_SKIPPED" {
			skipped = true
		}
	}
	if !skipped {
		t.Errorf("warnings = %+v, want W_SKILL_LINK_SKIPPED", result.Warnings)
	}
}

func TestAddSkillEscapingPath(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	bare, _ := newSkillRepo(t, r, map[string]string{"SKILL.md": skillDoc})
	_, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare), Path: "../outside"})
	requireFailure(t, err, "E_SKILL_SOURCE", "error.skill.source")
	_, err = addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare), Path: "pack:stream"})
	requireFailure(t, err, "E_SKILL_SOURCE", "error.skill.source")
}

func TestRemoveSkillCleansEverything(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	// Activate a project agent so the skill is materialized.
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "project", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	bare, _ := newSkillRepo(t, r, map[string]string{"SKILL.md": skillDoc})
	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "alpha")); err != nil {
		t.Fatalf("skill was not materialized: %v", err)
	}

	result, err := ops.RemoveSkill(r, root, "alpha", allowFile)
	if err != nil {
		t.Fatalf("RemoveSkill: %v", err)
	}
	if result.ID != "alpha" {
		t.Errorf("id = %q", result.ID)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "skills", "alpha")); !os.IsNotExist(err) {
		t.Error("the pool copy was kept")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Error("the materialization was kept")
	}
	if _, ok := readManifest(t, root).Skills["alpha"]; ok {
		t.Error("the manifest entry was kept")
	}
	var knowledge format.Knowledge
	if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &knowledge); err != nil {
		t.Fatal(err)
	}
	for _, id := range knowledge.Skills {
		if id == "alpha" {
			t.Error("the selection was kept")
		}
	}
}

func TestListSkills(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	bare, _ := newSkillRepo(t, r, map[string]string{"SKILL.md": skillDoc})
	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	skills, err := ops.ListSkills(root, allowFile)
	if err != nil {
		t.Fatalf("ListSkills: %v", err)
	}
	if len(skills) != 1 || skills[0].ID != "alpha" || !skills[0].Selected {
		t.Fatalf("skills = %+v", skills)
	}
	if skills[0].Source != fileURL(bare) || skills[0].Ref == "" {
		t.Errorf("source/ref = %q/%q", skills[0].Source, skills[0].Ref)
	}

	var knowledge format.Knowledge
	if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &knowledge); err != nil {
		t.Fatal(err)
	}
	knowledge.Skills = []string{"other"}
	if err := store.WriteJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), knowledge); err != nil {
		t.Fatal(err)
	}
	skills, err = ops.ListSkills(root, allowFile)
	if err != nil {
		t.Fatal(err)
	}
	if skills[0].Selected {
		t.Error("skill should not be selected")
	}
}

func TestUpdateSkillGit(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	run(t, r, "", "init", "-b", "main", seed)
	write(t, seed, "SKILL.md", skillDoc)
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "v1")
	bare := filepath.Join(base, "skill.git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main")
	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare)}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	old := readManifest(t, root).Skills["alpha"].Commit

	write(t, seed, "SKILL.md", "---\nname: alpha\ndescription: Alpha v2\n---\n# Alpha v2\n")
	write(t, seed, "run.sh", "#!/bin/sh\n")
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "v2")
	run(t, r, seed, "push", "origin", "main")

	result, err := ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "alpha", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("UpdateSkill: %v", err)
	}
	if !result.Changed || result.OldCommit != old || result.NewCommit == old {
		t.Fatalf("result = %+v (old %s)", result, old)
	}
	if got := string(readFile(t, filepath.Join(root, "loom", "skills", "alpha", "SKILL.md"))); !strings.Contains(got, "Alpha v2") {
		t.Errorf("pool copy = %q", got)
	}
	if entry := readManifest(t, root).Skills["alpha"]; entry.Commit != result.NewCommit {
		t.Errorf("manifest = %+v", entry)
	}
	var scripts bool
	for _, warning := range result.Warnings {
		if warning.Code == "W_SKILL_SCRIPTS" {
			scripts = true
		}
	}
	if !scripts {
		t.Errorf("warnings = %+v, want W_SKILL_SCRIPTS", result.Warnings)
	}

	again, err := ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "alpha", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("second UpdateSkill: %v", err)
	}
	if !again.UpToDate || again.Changed {
		t.Errorf("second result = %+v", again)
	}
}

func TestUpdateSkillPinnedSHA(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	run(t, r, "", "init", "-b", "main", seed)
	write(t, seed, "SKILL.md", skillDoc)
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "v1")
	pinned := run(t, r, seed, "rev-parse", "HEAD")
	write(t, seed, "SKILL.md", "---\nname: alpha\ndescription: v2\n---\n")
	run(t, r, seed, "add", "-A")
	run(t, r, seed, "commit", "-m", "v2")
	head := run(t, r, seed, "rev-parse", "HEAD")
	bare := filepath.Join(base, "skill.git")
	run(t, r, "", "init", "--bare", "-b", "main", bare)
	run(t, r, seed, "remote", "add", "origin", "--", bare)
	run(t, r, seed, "push", "-u", "origin", "main")

	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: fileURL(bare), Ref: pinned}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	result, err := ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "alpha", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("UpdateSkill: %v", err)
	}
	if !result.Pinned || !result.UpToDate || result.Changed {
		t.Errorf("pinned result = %+v", result)
	}
	if entry := readManifest(t, root).Skills["alpha"]; entry.Commit != pinned {
		t.Errorf("pinned commit moved: %+v", entry)
	}

	moved, err := ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "alpha", Ref: head, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("UpdateSkill --ref: %v", err)
	}
	if !moved.Changed || moved.NewCommit != head {
		t.Errorf("moved result = %+v", moved)
	}
	if entry := readManifest(t, root).Skills["alpha"]; entry.Ref != head || entry.Commit != head {
		t.Errorf("manifest = %+v", entry)
	}
}

func TestUpdateSkillPath(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	source := t.TempDir()
	write(t, source, "SKILL.md", skillDoc)
	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: source, From: "path"}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	write(t, source, "SKILL.md", "---\nname: alpha\ndescription: Alpha path v2\n---\n")
	result, err := ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "alpha", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("UpdateSkill: %v", err)
	}
	if !result.Changed {
		t.Fatalf("result = %+v", result)
	}
	var local bool
	for _, warning := range result.Warnings {
		if warning.Code == "W_SKILL_LOCAL_SOURCE" {
			local = true
		}
	}
	if !local {
		t.Errorf("warnings = %+v, want W_SKILL_LOCAL_SOURCE", result.Warnings)
	}
	again, err := ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "alpha", URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("second UpdateSkill: %v", err)
	}
	if !again.UpToDate {
		t.Errorf("second result = %+v", again)
	}
}

func TestUpdateSkillErrors(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, "")
	_, err := ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "nope", URLPolicy: allowFile})
	requireFailure(t, err, "E_SKILL_MISSING", "error.skill.missing")

	source := t.TempDir()
	write(t, source, "SKILL.md", skillDoc)
	if _, err := addSkill(t, r, root, ops.SkillAddOptions{Origin: source, From: "path"}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	_, err = ops.UpdateSkill(r, ops.SkillUpdateOptions{Root: root, ID: "alpha", URLPolicy: allowFile})
	requireFailure(t, err, "E_SKILL_SOURCE", "error.skill.source")
}
