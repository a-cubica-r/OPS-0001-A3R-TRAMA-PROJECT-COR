# Servidores MCP

Trama comparte los servidores MCP **del equipo** igual que las instrucciones y
las skills: una definición en el loom, traducida para cada agente y
materializada fuera de git. Los MCP personales se quedan en la configuración de
usuario de cada agente; Trama nunca la lee ni la escribe. Se admiten servidores
`local` (stdio) y `remote` (Streamable HTTP).

Trama nunca ejecuta un comando MCP. Solo escribe la configuración que espera
cada agente.

## Archivo canónico

Un archivo por servidor: `loom/knowledge/main/mcp/<nombre>.json`. `<nombre>` es
un segmento seguro y también el nombre del servidor.

```json
{
  "format": 1,
  "type": "local",
  "command": "npx",
  "args": ["-y", "@hovecapital/read-only-postgres-mcp-server"],
  "env": {
    "DB_HOST": "${JLM_DB_DB_HOST}",
    "DB_PASSWORD": "${JLM_DB_DB_PASSWORD}"
  },
  "repos": ["*"],
  "claude": {},
  "opencode": {}
}
```

Un servidor remoto sustituye `command`, `args` y `env` por `url` y `headers`
opcionales.

- `type`: `local` exige `command` y acepta `args` y `env`; `remote` exige una
  `url` `http`/`https` y acepta `headers`. `file://` se rechaza.
- `repos`: nombres del `loom.json`, o `["*"]` (por defecto). Un nombre que no
  está en el manifest produce `W_MCP_UNKNOWN_REPO`.
- `os`: lista opcional de `windows` y/o `linux`; se omite para todos los
  sistemas. Un valor desconocido deja la definición inválida. El servidor no se
  materializa en otro sistema, `mcp :list` muestra la columna y el filtro no
  entra en el hash de confianza.
- `${TRAMA_LOOM}`: referencia reservada permitida solo en `command` y `args`; se
  resuelve a la ruta absoluta del loom con separadores nativos al materializar.
  En `env`, `headers` y `url` es inválida. El hash de confianza usa el texto sin
  resolver y la pregunta de confianza muestra el comando resuelto. OpenCode la
  escribe resuelta, igual que Claude. `loom :push` la acepta porque no es un
  literal secreto.
- `claude` / `opencode`: overrides por agente, nunca de forma libre. `claude`
  acepta solo `timeout`; `opencode` acepta solo `timeout`, `enabled`/`disabled` y
  `oauth`. Usa `enabled` o `disabled`, nunca ambos. `oauth` es `false`, `{}` o un
  objeto cuyos valores de texto son todos referencias `${NOMBRE}`, excepto
  `scope`, que puede ser literal. Cualquier otra clave o valor —incluidos
  `command`, `args`, `env`, `environment`, `url`, `headers` y `type`— deja la
  definición inválida (`W_MCP_INVALID`), así que un override nunca puede cambiar
  el comando en el que se confía, sus argumentos, su entorno ni su URL.
- **Solo referencias** en `env`, `headers` y credenciales de la URL: exactamente
  `${NOMBRE}`, con `NOMBRE` en `[A-Z_][A-Z0-9_]*`. Un valor literal, un default
  como `${NOMBRE:-x}`, campos desconocidos o un `format` más nuevo hacen la
  definición inválida; se omite con `W_MCP_INVALID` y nunca falla el comando.

## Traducción

| | Claude Code | OpenCode |
|---|---|---|
| Archivo (modo repo) | `.mcp.json` en la raíz del repo | `mcp` en el `opencode.json` generado |
| Archivo (modo proyecto) | `.mcp.json` en la raíz del proyecto | el `opencode.json` del proyecto |
| Local | `command` + `args` + `env` | `type: "local"`, `command` como arreglo, `environment` |
| Remoto | `type: "http"`, `url`, `headers` | `type: "remote"`, `url`, `headers` |
| Referencia | `${NOMBRE}` | `{env:NOMBRE}` |
| Esquema | — | V2 (`mcp.servers.<nombre>`) para 2.x y desconocida; V1 solo para una 1.x detectada |
| Activar/desactivar | — | V2 usa `disabled`; V1 usa `enabled` |
| Claves de OAuth | — | V2 usa `client_id`/`client_secret`; V1 conserva `clientId`/`clientSecret` |

OpenCode 2.x escribe `disabled` (`enabled: false` pasa a `disabled: true`); V1
escribe `enabled` (`disabled: true` pasa a `enabled: false`). En V2, las claves
`clientId` y `clientSecret` de `oauth` pasan a `client_id` y `client_secret`; V1
conserva los nombres originales. El resto de claves de `oauth` y `scope` no
cambian, y las referencias siguen siendo `{env:NOMBRE}` en ambos layouts.

En Windows el driver de Claude envuelve como `command: "cmd"`,
`args: ["/c", ...]` un comando local que resuelve a `.cmd` o `.bat`; resuelve con
`PATHEXT` sin ejecutar nada. El driver de OpenCode nunca envuelve. El archivo
canónico es igual en todos los sistemas.

Los archivos generados siguen las reglas de siempre: registrados en
`state.json` con hash, excluidos de git, sin sobrescribir un archivo versionado o
ajeno, y una edición local se conserva con `W_LOCAL_EDIT`.

## Selección y confianza

Un servidor llega a un repo cuando `repos` lo contiene o tiene `"*"`, el agente
está activo, el miembro no lo desactivó y, para un servidor local, el miembro
confía en él. En modo proyecto se escribe en la raíz del proyecto todo servidor
que llegue a al menos un repositorio.

La primera vez que un servidor local se materializaría en una máquina, Trama
muestra el comando, sus argumentos y los nombres de las variables referenciadas,
avisa de que el comando podrá leer todas las variables de entorno del miembro y
de que su salida llega al proveedor del modelo, y pregunta
`¿Confiar en el servidor MCP <nombre>? [s/N]` (por defecto no). La respuesta se
guarda como hash de `type + command + args` **y los overrides normalizados de
`claude`/`opencode`** en `.trama/state.json`; un comando, argumento u override
distinto vuelve a preguntar. Sin terminal o con `--json`, un servidor sin
confianza no se materializa y `W_MCP_UNTRUSTED` lo lista. Los remotos no
preguntan.

```powershell
trama mcp :list
trama mcp :disable "posgrados-railway"
trama mcp :enable "posgrados-railway"
```

El opt-out es personal y local; nunca va al loom.

## Conflictos

Si un repo versiona `.mcp.json` o tiene su propio `opencode.json`, Trama no lo
toca: `W_TARGET_TRACKED`, y ese agente no recibe los MCP del loom en ese repo.
Impórtalo con `knowledge :import` y confirma la limpieza si quieres moverlo al
loom.

## Importación

`knowledge :import --from repo|path` reconoce `.mcp.json` y la sección `mcp` de
`opencode.json`/`opencode.jsonc` (V1 y V2). Escribe un archivo canónico por
servidor, convierte **todo** valor literal de `env` y `headers` (y credenciales
de la URL) en `${<SERVIDOR>_<CLAVE>}`, conserva las referencias existentes,
convierte `{env:NOMBRE}` en `${NOMBRE}` y lista las variables creadas sin sus
valores. Un nombre que ya existe se importa en
`context/imported/<origen>/mcp/` y se reporta como conflicto. `opencode.jsonc` se
normaliza primero (se quitan comentarios y comas finales fuera de cadenas); si no
es JSONC válido se omite con `W_IMPORT_JSONC_INVALID` y no se importa. El
`.mcp.json` crudo nunca se copia y la sección `mcp` se quita del
`opencode.json`/`opencode.jsonc` importado.

Define los valores en tu propio entorno. `project :doctor` informa cada variable
referenciada como definida o faltante (solo presencia) y si el ejecutable local
está en `PATH`. Para los servidores que llegan a OpenCode también avisa
`W_MCP_VAR_CHARS` cuando un valor presente contiene `$`, `{`, `}` o `%`; el valor
solo se examina en memoria y nunca se imprime, guarda ni registra, tampoco su
longitud. En Windows, tras crear o cambiar una variable, reabre el agente; en
OpenCode 2.x, detén su servicio en segundo plano o reinicia el equipo (en la
validación real, OpenCode no vio la variable hasta reiniciar).

## Seguridad

- El loom guarda solo referencias. `loom :push` rechaza una definición con un
  valor literal en `env` o `headers`, o con credenciales en una URL
  (`E_LOOM_SECRET_SUSPECT`).
- Trama nunca ejecuta un comando MCP. Lee el valor de una variable solo en
  memoria para el aviso de caracteres de OpenCode (`W_MCP_VAR_CHARS`) y nunca lo
  imprime, guarda ni registra.
- Un proceso MCP local hereda todo el entorno del usuario, así que cualquier
  servidor local de cualquier proyecto puede leer los secretos de los demás. La
  pregunta de confianza lo dice; consulta [security.md](security.md).
- El **propio agente** también puede leer las variables del usuario. En la
  validación real, cuando el MCP falló, OpenCode usó `psql` con la contraseña de
  la base tomada de su entorno. Trata la shell del agente como si tuviera el mismo
  acceso que el miembro: prefiere `permission bash: ask` en el repositorio y un
  usuario de base de datos de **solo lectura** para cada MCP.
- No se ha descartado que los valores con `$`, `{`, `}` o `%` fallen en la
  sustitución `{env:}` de OpenCode. Usa contraseñas alfanuméricas (y evita esos
  caracteres) en las variables que expande una referencia `{env:NOMBRE}`.

Consulta [commands.md](commands.md) para la CLI completa y
[troubleshooting.md](troubleshooting.md) para Windows, `cmd /c` y headers
remotos.
