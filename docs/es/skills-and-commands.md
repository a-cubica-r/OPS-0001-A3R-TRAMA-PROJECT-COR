# Skills y comandos canónicos

## Skills

Una skill es una carpeta con `SKILL.md` (frontmatter `name` y `description`).

```bash
trama skill :add https://github.com/<org>/<skills> --path spring --ref v1.2.0
trama skill :list
trama skill :remove spring
```

`--from path <carpeta>` acepta una carpeta local y avisa de que otros miembros no
pueden reproducirla. Nunca se copian enlaces; los scripts se listan con
`W_SKILL_SCRIPTS` y nunca se ejecutan.

## Comandos y subagentes canónicos

Escribe `loom/knowledge/main/commands/<nombre>.md` o
`loom/knowledge/main/agents/<nombre>.md`:

```markdown
---
name: review
description: Revisar un cambio
claude:
  allowed-tools: Read
opencode:
  agent: build
---
Cuerpo del prompt.
```

Cada driver lo traduce: Claude Code recibe `name`, `description` y las claves
`claude:`; OpenCode recibe `description` y las claves `opencode:`, más
`mode: subagent` en subagentes. Un archivo con el mismo nombre en
`loom/knowledge/main/adapters/<agente>/commands/` o `agents/` reemplaza la
traducción tal cual. El frontmatter inválido se omite con
`W_CANONICAL_INVALID` y no rompe la materialización.
