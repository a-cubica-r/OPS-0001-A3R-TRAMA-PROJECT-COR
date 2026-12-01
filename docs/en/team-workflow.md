# Team workflow

- Publish loom changes with `trama loom :push`; receive them with
  `trama loom :pull`.
- `loom :push` refuses secrets, commits only the loom and never forces. If the
  remote is ahead it asks for `:pull`.
- `loom :pull` refuses a dirty loom, validates the remote formats, fast-forwards
  only and re-materializes the agents. New repos are reported but not cloned;
  removed repos undo only their recorded materializations and keep the clone.
- `repo :check` reads each repo's remote pointer and reports
  `ok`, `missing`, `foreign`, `invalid`, `unreachable` or `no-clone`.
- `project :migrate` backs up `.trama/backup/`, applies pending format
  migrations, migrates pointers with a scoped commit and restores on failure.
  Publish with `loom :push`.
- `project :doctor` reports pending migrations, pointer mismatches and
  unexpected agent files.

```bash
trama loom :pull
trama repo :check
trama project :doctor
```
