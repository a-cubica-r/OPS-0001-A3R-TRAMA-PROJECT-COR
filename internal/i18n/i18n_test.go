package i18n

import (
	"strings"
	"testing"
)

func TestTSubstitutesParams(t *testing.T) {
	cases := []struct {
		name  string
		lang  string
		key   string
		param string
		value string
	}{
		{"version en", "en", "cli.version", "version", "9.9.9"},
		{"version es", "es", "cli.version", "version", "9.9.9"},
		{"unknown action en", "en", "error.cli.unknown_action", "action", ":foo"},
		{"unknown action es", "es", "error.cli.unknown_action", "action", ":foo"},
		{"unknown subject en", "en", "error.cli.unknown_subject", "subject", ":bar"},
		{"unknown subject es", "es", "error.cli.unknown_subject", "subject", ":bar"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			placeholder := "{" + tc.param + "}"
			base := T(tc.lang, tc.key, nil)
			if !strings.Contains(base, placeholder) {
				t.Fatalf("T(%q, %q) does not contain %q", tc.lang, tc.key, placeholder)
			}

			got := T(tc.lang, tc.key, map[string]string{tc.param: tc.value})
			want := strings.ReplaceAll(base, placeholder, tc.value)
			if got != want {
				t.Errorf("T(%q, %q) = %q, want %q", tc.lang, tc.key, got, want)
			}
		})
	}
}

func TestTMissingParamStaysLiteral(t *testing.T) {
	base := T("en", "cli.version", nil)

	got := T("en", "cli.version", map[string]string{"other": "x"})
	if got != base {
		t.Errorf("T with an unrelated param = %q, want %q", got, base)
	}
	if !strings.Contains(got, "{version}") {
		t.Errorf("T = %q, want the literal placeholder {version}", got)
	}
}

func TestTUnsupportedLangUsesEnglish(t *testing.T) {
	params := map[string]string{"version": "1.2.3"}
	want := T("en", "cli.version", params)

	for _, lang := range []string{"fr", ""} {
		if got := T(lang, "cli.version", params); got != want {
			t.Errorf("T(%q) = %q, want English %q", lang, got, want)
		}
	}
}

func TestTFallsBackToEnglishForKey(t *testing.T) {
	dicts := map[string]map[string]string{
		"en": en,
		"es": map[string]string{},
	}

	got := translate(dicts, "es", "cli.version", nil)
	want := T("en", "cli.version", nil)
	if got != want {
		t.Errorf("translate with a missing Spanish key = %q, want English %q", got, want)
	}
}

func TestTUnknownKeyReturnsKey(t *testing.T) {
	const key = "cli.unknown_key"

	for _, lang := range []string{"en", "es"} {
		if got := T(lang, key, nil); got != key {
			t.Errorf("T(%q, %q) = %q, want the key", lang, key, got)
		}
	}
}

func TestDictionaryParity(t *testing.T) {
	for key := range en {
		if _, ok := es[key]; !ok {
			t.Errorf("key %q is in en but missing in es", key)
		}
	}
	for key := range es {
		if _, ok := en[key]; !ok {
			t.Errorf("key %q is in es but missing in en", key)
		}
	}
}

func TestRequiredKeysExist(t *testing.T) {
	required := []string{
		"cli.version",
		"cli.version.full",
		"cli.help",
		"error.cli.unknown_action",
		"error.cli.unknown_subject",
		"error.cli.unknown_flag",
		"error.cli.missing_action",
		"error.cli.missing_value",
		"error.cli.arg_position",
		"error.cli.too_many_args",
		"error.cli.missing_arg",
		"error.cli.multiple_actions",
		"error.cli.duplicate_flag",
		"error.cli.invalid_value",
		"error.cli.flag_conflict",
		"error.cli.import_flag_conflict",
		"error.cli.json_help_conflict",
		"error.cli.not_implemented",
		"error.url.invalid",
		"error.url.scheme",
		"error.format.invalid",
		"error.format.newer",
		"error.store.read",
		"error.store.write",
		"error.store.not_found",
		"error.project.not_found",
		"error.migrate.missing",
		"error.migrate.broken",
		"error.migrate.pending",
		"error.migrate.failed",
		"error.config.invalid_lang",
		"error.config.no_dir",
		"error.config.unreadable",
		"cli.config.ignored",
		"cli.config.reason.format_invalid",
		"cli.config.reason.format_newer",
		"cli.config.reason.read",
		"cli.config.reason.other",
		"error.git.missing",
		"error.git.too_old",
		"error.git.timeout",
		"error.git.auth",
		"error.git.failed",
		"error.guard.path",
		"error.repo.busy",
		"error.repo.exists",
		"error.repo.not_found",
		"error.repo.missing_clones",
		"error.repo.fetch_failed",
		"error.repo.invalid_name",
		"error.repo.missing",
		"error.import.exists",
		"error.import.source",
		"warn.import.conflict",
		"warn.import.link_skipped",
		"warn.import.too_large",
		"warn.import.secret_skipped",
		"warn.import.skill_invalid",
		"warn.import.legacy_adapter",
		"warn.import.cleanup_skipped",
		"warn.import.nothing",
		"error.loom.no_remote",
		"error.loom.secret_suspect",
		"error.loom.behind",
		"error.loom.dirty",
		"error.loom.diverged",
		"cli.loom.push.changes",
		"cli.loom.push.committed",
		"cli.loom.push.pushed",
		"cli.loom.push.up_to_date",
		"cli.loom.pull.done",
		"cli.loom.pull.up_to_date",
		"cli.loom.pull.relinked",
		"cli.loom.pull.new_repos",
		"cli.loom.pull.removed_repos",
		"cli.repo.check.none",
		"cli.repo.check.repo",
		"cli.repo.check.state",
		"cli.repo.check.ok",
		"cli.repo.check.missing",
		"cli.repo.check.foreign",
		"cli.repo.check.invalid",
		"cli.repo.check.unreachable",
		"cli.repo.check.no_clone",
		"error.agent.not_declared",
		"error.agent.unknown",
		"error.agent.active",
		"error.agent.not_active",
		"error.skill.missing",
		"error.skill.invalid",
		"error.skill.exists",
		"error.skill.source",
		"warn.skill.scripts",
		"warn.skill.local_source",
		"warn.skill.link_skipped",
		"warn.canonical.invalid",
		"warn.target.tracked",
		"warn.target.exists",
		"warn.local_edit",
		"warn.strategy.fallback",
		"error.git.identity",
		"error.git.hook_failed",
		"error.git.restore_failed",
		"error.pointer.foreign",
		"error.pointer.not_ours",
		"error.pointer.missing",
		"warn.push_skipped",
		"warn.push.reason.no_upstream",
		"warn.push.reason.foreign_commits",
		"warn.public_repo_private_loom",
		"cli.repo.add.done",
		"cli.repo.manifest.local",
		"cli.repo.list.empty",
		"cli.repo.list.entry",
		"cli.repo.list.clone.present",
		"cli.repo.list.clone.missing",
		"cli.repo.remove.done",
		"cli.repo.remove.clone_kept",
		"cli.repo.remove.no_clone",
		"cli.project.join.done",
		"cli.repo.fetch.done",
		"cli.repo.fetch.none",
		"cli.repo.fetch.failed",
		"cli.repo.missing.list",
		"cli.repo.missing.ask",
		"cli.agent.add.done",
		"cli.agent.add.repos",
		"cli.agent.add.no_repos",
		"cli.agent.add.claude_imports",
		"cli.agent.remove.done",
		"cli.agent.list.empty",
		"cli.agent.list.entry",
		"cli.skill.add.done",
		"cli.skill.push",
		"cli.skill.list.empty",
		"cli.skill.list.id",
		"cli.skill.list.source",
		"cli.skill.list.ref",
		"cli.skill.list.selected",
		"cli.skill.list.agents",
		"cli.skill.remove.done",
		"cli.import.done",
		"cli.import.dry_run",
		"cli.import.source",
		"cli.import.target",
		"cli.import.action",
		"cli.import.action.copy",
		"cli.import.action.skill",
		"cli.import.action.skip-identical",
		"cli.import.action.conflict",
		"cli.import.action.excluded",
		"cli.import.cleanup",
		"cli.import.cleanup.none",
		"cli.import.cleanup.list",
		"cli.import.cleanup.ask",
		"cli.import.push",
		"cli.agent.list.active",
		"cli.agent.list.inactive",
		"cli.project.link.done",
		"cli.project.link.none",
		"cli.project.unlink.done",
		"cli.project.unlink.none",
		"cli.project.status.loom",
		"cli.project.status.clean",
		"cli.project.status.dirty",
		"cli.project.status.repo",
		"cli.project.status.present",
		"cli.project.status.missing",
		"cli.project.status.agent",
		"cli.project.status.no_agents",
		"cli.yes",
		"cli.no",
		"cli.project.doctor.links",
		"cli.project.doctor.version",
		"cli.project.doctor.version_unknown",
		"cli.version.ok",
		"cli.version.newer",
		"cli.version.older",
		"cli.version.unknown",
		"cli.project.doctor.repo_missing",
		"cli.project.doctor.pointer_missing",
		"cli.project.doctor.pointer_foreign",
		"cli.project.doctor.pointer_invalid",
		"cli.project.doctor.target_tracked",
		"cli.project.doctor.target_unexpected",
		"cli.project.doctor.migration_pending",
		"cli.project.status.migration_pending",
		"cli.project.migrate.plan",
		"cli.project.migrate.file",
		"cli.project.migrate.done",
		"cli.project.migrate.up_to_date",
		"cli.project.migrate.relinked",
		"cli.project.migrate.push",
		"cli.project.doctor.duplicate_skills",
		"cli.project.doctor.ok",
		"cli.mode.repo",
		"cli.mode.project",
		"cli.strategy.reference",
		"cli.strategy.link",
		"cli.strategy.copy",
		"cli.value.none",
		"error.project.dir_not_empty",
		"error.project.invalid_name",
		"error.project.inside_repo",
		"error.project.nested",
		"cli.project.new.done",
		"cli.project.new.remote",
		"cli.lang.show",
		"cli.lang.set",
		"cli.lang.origin.flag",
		"cli.lang.origin.env",
		"cli.lang.origin.config",
		"cli.lang.origin.default",
	}

	for _, key := range required {
		if _, ok := en[key]; !ok {
			t.Errorf("en is missing %q", key)
		}
		if _, ok := es[key]; !ok {
			t.Errorf("es is missing %q", key)
		}
	}
}

func TestResolveLang(t *testing.T) {
	cases := []struct {
		name string
		flag string
		env  string
		want string
	}{
		{"flag wins over env", "es", "en", "es"},
		{"env when flag is empty", "", "es", "es"},
		{"default when both are empty", "", "", "en"},
		{"invalid flag falls back to env", "fr", "es", "es"},
		{"invalid flag and env fall back to default", "fr", "de", "en"},
		{"flag en wins over env es", "en", "es", "en"},
		{"invalid env falls back to default", "", "fr", "en"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveLang(tc.flag, tc.env); got != tc.want {
				t.Errorf("ResolveLang(%q, %q) = %q, want %q", tc.flag, tc.env, got, tc.want)
			}
		})
	}
}
