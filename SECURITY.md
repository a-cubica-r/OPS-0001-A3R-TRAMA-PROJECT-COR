# Security policy

## Reporting

Report vulnerabilities privately through GitHub Security Advisories in this
repository. Do not open a public issue for a security problem. Include the
version (`trama --version`), the operating system, the command and, if possible,
`project :doctor --json`.

## Scope

Trama writes inside code repositories, reads the loom and runs git. Security
issues include path escapes, overwriting or deleting user files, following
links when removing materializations, leaking secrets into the loom or imports,
executing imported content, and installer checksum or PATH problems.

## What Trama never does

- Execute files from skills, imports or `tools/`.
- Force-push, use `--no-verify`, or delete a clone.
- Store credentials.
- Download over plain HTTP: installers accept HTTPS or a local test folder and
  verify SHA-256.
