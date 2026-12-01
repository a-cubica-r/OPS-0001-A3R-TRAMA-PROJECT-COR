# Skills and canonical commands

## Skills

A skill is a folder with `SKILL.md` (frontmatter `name` and `description`).

```bash
trama skill :add https://github.com/<org>/<skills> --path spring --ref v1.2.0
trama skill :list
trama skill :remove spring
```

`--from path <folder>` accepts a local folder and warns that other members
cannot reproduce it. Links are never copied; scripts are listed with
`W_SKILL_SCRIPTS` and never executed.

## Canonical commands and subagents

Write `loom/knowledge/main/commands/<name>.md` or
`loom/knowledge/main/agents/<name>.md`:

```markdown
---
name: review
description: Review a change
claude:
  allowed-tools: Read
opencode:
  agent: build
---
Prompt body.
```

Each driver translates it: Claude Code gets `name`, `description` and the
`claude:` keys; OpenCode gets `description` and the `opencode:` keys, plus
`mode: subagent` for subagents. A file with the same name under
`loom/knowledge/main/adapters/<agent>/commands/` or `agents/` replaces the
translation verbatim. Invalid frontmatter is skipped with
`W_CANONICAL_INVALID` and does not break materialization.
