---
name: cmd-trama-normalize
description: Normalize everything imported into the loom to Trama's structure and remove the imported leftovers
source: builtin
version: 1.2.1
---
# Normalize imported knowledge

Answer in the user's language. This command is shipped with Trama and is updated
with each release; a file with the same name in the loom replaces it.

## What Trama is

Trama shares the knowledge of the team's AI agents from one **loom** git
repository. The **project** is a folder with `.trama/state.json`, the `loom/`
checkout and one clone per repository under `repos/`. A code repository receives
only a small pointer (`.trama-loomref.json`) and generated agent files; Trama
never touches its code. Knowledge lives under `loom/knowledge/main/`; skills live
in `loom/skills/`; drivers translate commands, subagents, skills and MCP servers
for each agent at materialization time.

From a repository the loom is `../../loom/`; from the project root it is
`loom/`. Never edit `repos/`. Never store secrets: only variable names and
`${NAME}` references. Never execute anything from the loom or `tools/`.

## Strict scope

1. Run `trama knowledge :imports --json` first.
2. Work only on the `pending` entries it returns and on files under
   `loom/knowledge/main/context/imported/`.
3. Everything else is read-only, except the writes allowed below.

## Write rules

- You may create new files and add clearly delimited sections to existing files
  (`AGENTS.md`, `context/*.md`).
- Never rewrite, move or delete a file that is not in the ledger or under
  `imported/`.
- Never touch `repos/`.
- Never write secret values.

## Destination by kind

- General instructions → a section in `knowledge/main/AGENTS.md`.
- Project context → `knowledge/main/context/project.md`, `architecture.md`,
  `conventions.md` and `environment.md`, adding or creating.
- Decisions → `knowledge/main/context/decisions/ADR####-<slug>.md`.
- Plans → `knowledge/main/context/plans/`.
- Commands and subagents → canonical Markdown in `knowledge/main/commands/` and
  `knowledge/main/agents/`, following the naming convention in
  `context/conventions.md` when it defines one.
- Skills → suggest `trama skill :add --from path <folder>`; do not copy them by
  hand.
- MCP servers → `knowledge/main/mcp/<name>.json` with `${NAME}` references only.
- Documentation → `loom/documents/`; tools → `loom/tools/`.

## Cleanup

After normalizing one item, delete its copy under
`knowledge/main/context/imported/` (and the `structural` files it replaced) and
run `trama knowledge :settle "<path>"` for each ledger path. If an item cannot be
normalized safely, keep it, report it and do not settle it.

## Verification

Run `trama project :link`, `trama project :status` and `trama project :doctor`.
Check that no relative link in the loom `.md` files is broken. Finish with a table
of origin, destination and action, plus what is pending and what needs a human
decision. Never run `trama loom :push`: the user does that.
