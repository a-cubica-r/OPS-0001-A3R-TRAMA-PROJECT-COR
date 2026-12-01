# Concepts

- **Project**: the local folder with `.trama/state.json`, the `loom/` checkout
  and the `repos/` clones. It is not itself a git repository.
- **Loom**: the shared git repository that holds the manifest (`loom.json`), the
  knowledge (`knowledge/main/`), the skill pool (`skills/`) and the adapters.
- **Repo**: a code repository cloned under `repos/<name>/`. Trama only writes
  its pointer and its materialized agent files.
- **Pointer**: `.trama-loomref.json`, committed in every code repo, saying which
  loom owns it.
- **Knowledge**: `knowledge/main/knowledge.json` selects skills, declares the
  supported agents and the exposed documents/tools.
- **Driver**: the declarative rules for one agent (Claude Code, OpenCode): target
  paths, strategies and version probe.
- **Materialization**: the files Trama writes in a repo or at the project root.
  Every entry is recorded in `.trama/state.json` and can be undone.
- **Modes**: `repo` agents live inside `repos/<name>/`; `project` agents live at
  the project root and see everything.
- **Strategies**: `reference` (generated import), `link` (junction/symlink) and
  `copy`; unavailable strategies fall back to `copy` with a warning.
