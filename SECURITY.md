# Security policy

## Reporting a vulnerability

Please report security issues **privately** using GitHub's Private Vulnerability
Reporting on this repository (Security → Report a vulnerability) or a GitHub
Security Advisory. Do not open a public issue with exploit details, tokens,
passphrases, database dumps or hostnames.

Useful details: affected version/commit, the route or command involved, the
expected and observed behaviour, and a minimal reproduction with fake data.

## Secrets and shared hosting

INVC is a local-first, shared-store tool. Keep in mind:

- `who`/operator names are attribution, not authentication.
- A station token (static `--token` or scoped `invc_...` token) is a shared
  credential. The static token is admin; update push is code execution for a
  token holder. Treat tokens like passwords.
- The phone-listener passphrase (`X-Invc-Phone`) unlocks the phone terminal,
  which exposes `/api/v1/command`, so it carries station command authority.
- Never commit `dev.db`, backups, `invc.env`, `config.json`,
  `phone-passphrase.txt`, TLS private keys/certificates, VAPID keys, `.env`
  files, or logs containing tokens. The repository `.gitignore` covers the
  common local artifacts; check `git status` before pushing.
- Report leaked credentials by rotating/revoking them (rotate the phone
  passphrase, revoke scoped tokens, replace `INVC_TOKEN`) and opening a private
  report if the leak is in this repository.

## Scope

This policy covers the INVC repository and binaries built from it. The hosted
instance, database contents and network credentials are owned and operated by
the shop owner.
