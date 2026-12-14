# Security Policy

## Supported Versions

This project is currently maintained on a best-effort basis. Security fixes are applied to the latest code on the default branch.

## Reporting a Vulnerability

If you discover a security vulnerability, please **do not** report it in a public issue.

Instead, contact the repository maintainer privately (for example via GitHub private contact/security advisory if enabled) with:

- a description of the issue
- reproduction steps / proof of concept
- affected version/commit
- potential impact

You can expect an initial acknowledgement as soon as practical.

## Deployment Security Notes

CDCS is designed for trusted intranet environments. When deploying:

- Run behind a trusted network boundary and/or reverse proxy; use HTTPS where appropriate.
- Restrict access with the built-in segment gate and IP whitelist (least privilege).
- Protect `data/system.db` (contains business records and account metadata) with proper file permissions and backups.
- Perform first-admin registration in a controlled environment.
- Review audit logs regularly.
