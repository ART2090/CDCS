# Contributing

Thanks for your interest in contributing to CDCS.

## How to Contribute

- **Bug reports / feature requests**: open an Issue with clear steps, expected behavior, and environment info.
- **Pull requests**: keep changes focused and small when possible. Describe the problem and the solution.

## Development Setup

Requirements:
- Go 1.26+

```bash
go mod tidy
go test ./...
go build -o dcds-server .
./dcds-server -addr 127.0.0.1:8080 -data ./data
```

## Guidelines

- Keep code style consistent with the existing codebase.
- Add or update tests when changing behavior.
- Do not commit runtime data (`data/`), binaries, or vendor directories.
- Avoid adding secrets, real IPs, real personal data, or internal organization information to code/docs/tests.
- For UI changes, include screenshots in the PR when practical.

## Security Issues

Please do **not** open public issues for sensitive security vulnerabilities. See [SECURITY.md](SECURITY.md).
