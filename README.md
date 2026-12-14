# Classified Document Circulation System (CDCS)

English | [中文](README_CN.md)

A lightweight web system for registering, circulating, and tracking physical classified documents. Backend: Go + SQLite (single file). Frontend: vanilla HTML/CSS/JS. No external runtime dependency.

> Designed for small teams / intranet environments to record circulation and audit trails of paper documents. It provides workflow records and access controls to improve work efficiency and address the frustration of poor handwriting in paper ledgers making records difficult to find, but it does **not** replace your organization's security policies or physical document controls.

## Features

- **IP-as-account**: the client IP is used as the account (auto-detected). Login requires only a password; the first registered account becomes admin.
- **Document registration & circulation**: register paper documents (issue info, classification, copies, etc.). Each copy is tracked independently; supports receive, reject-and-transfer, and batch transfer.
- **History & audit trail**: every action records actor, time, and remark for traceability.
- **Archiving workflow**: admins batch-archive documents to generate a printable handover sheet, then mark it as completed after offline sign-off.
- **Access control**: IP whitelist strict mode + login/register page network-segment gate (loopback `127.0.0.1` is always allowed to prevent lockout).
- **Audit logs**: administrative actions (whitelist, role transfer, archive, etc.) are logged.

## Quick Start

### Requirements

- Go 1.26+

### Build & Run

```bash
go build -o dcds-server .
./dcds-server
# Default: listen 0.0.0.0:8080, data dir ./data

# Custom listen address / data dir
./dcds-server -addr 0.0.0.0:9000 -data /var/lib/dcds
```

Open: `http://<server-ip>:8080`

> On first start, the app creates `data/system.db` automatically. Ensure the process has read/write permission to the data directory.

## First-Time Setup

1. Register from an allowed network segment. **The first registered account becomes admin automatically.**
2. Open admin panel: `http://<server-ip>:8080/static/admin.html`
3. Recommended initialization:
   - **IP Segments**: configure segments allowed to access login/register pages (default: `127.0.0.1/32` only).
   - **IP Whitelist**: add colleague IPs and bind users; enable strict mode when ready.
   - **Users**: manage users / transfer admin role.
   - **Issuing Units**: maintain common issuing units.
   - **Register Document**: register paper documents; when copies > 1, records are created per copy.

## Key Rules

- **Login/register segment gate**: only configured segments can access login/register pages. Default is `127.0.0.1/32` only. `127.0.0.1` / `::1` is always allowed.
- **Whitelist strict mode**: when enabled, non-admin access requires the IP to be whitelisted and bound to the account. Loopback is always allowed.
- **Account = IP**: if DHCP changes a user's IP, an admin must update the whitelist binding.
- **Lockout recovery** (run on the server host):
  ```bash
  sqlite3 data/system.db "UPDATE settings SET value='off' WHERE key='whitelist_mode';"
  ```

## Architecture

```mermaid
flowchart LR
    U[Browser User] -->|HTTP| S[Go HTTP Server]
    S --> M[Middleware\nSession / Segment Gate / IP Whitelist / Admin Check]
    M --> H[Handlers\nAuth / Document Flow / Admin]
    H --> ST[Store\nBusiness Transactions / Audit]
    ST --> DB[(SQLite\n data/system.db)]
    S --> FE[Static Frontend\nHTML/CSS/JS]
```

### Project Layout

```
.
├── main.go                 # Entry: routes & middleware wiring
├── internal/
│   ├── db/                 # SQLite init, schema & migrations
│   ├── model/              # Data models & constants
│   ├── store/              # Data access & business transactions
│   ├── middleware/          # Session, IP/segment gate, auth checks
│   └── handler/            # API handlers
├── static/                 # Frontend pages and assets
├── docs/                   # User guide and technical docs (Chinese)
├── data/                   # Runtime data (not committed)
├── go.mod / go.sum
├── README.md / README_CN.md
├── CONTRIBUTING.md
└── SECURITY.md
```

## Screenshots

**Login / Register**

![Login page](docs/screenshots/login.png)

**Document workspace (to-do list)**

![Document workspace](docs/screenshots/main-todos.png)

## Data & Backup

- Database is a single file: `data/system.db`.
- Backup: stop the service and copy the file, or use sqlite3 online backup.
- `data/` is ignored by `.gitignore` by default; never commit real data.

## Security Notes

This project is intended for trusted intranet use. For deployment, at minimum:

- Put the service behind a trusted network/reverse proxy; enable HTTPS and access controls as appropriate.
- The first registered account becomes admin — perform initial setup in a controlled environment.
- Default segment allows loopback only; add segments/whitelist entries with least privilege.
- Back up the database regularly and restrict file permissions.

See [SECURITY.md](SECURITY.md).

## Development

```bash
go mod tidy
go test ./...
go build -o dcds-server .
```

## Contributing

Issues and PRs are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
