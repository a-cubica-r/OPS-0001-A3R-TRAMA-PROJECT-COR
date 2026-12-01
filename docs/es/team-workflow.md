# Flujo de equipo

- Publica cambios del loom con `trama loom :push`; recíbelos con
  `trama loom :pull`.
- `loom :push` rechaza secretos, comitea solo el loom y nunca fuerza. Si el
  remoto está adelantado pide `:pull`.
- `loom :pull` rechaza un loom sucio, valida los formatos remotos, solo hace
  fast-forward y re-materializa los agentes. Los repos nuevos se avisan pero no
  se clonan; los quitados deshacen solo sus materializaciones y conservan el clon.
- `repo :check` lee el pointer remoto de cada repo e informa
  `ok`, `missing`, `foreign`, `invalid`, `unreachable` o `no-clone`.
- `project :migrate` respalda `.trama/backup/`, aplica migraciones de formato,
  migra pointers con commit acotado y restaura ante fallo. Publica con
  `loom :push`.
- `project :doctor` informa migraciones pendientes, pointers inconsistentes y
  archivos de agente inesperados.

```bash
trama loom :pull
trama repo :check
trama project :doctor
```
