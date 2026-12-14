# Screenshots

UI screenshots of the system.

- `login.png` - Login / register page
- `main-todos.png` - Document workspace (to-do list)

## Suggested additional captures

- `main-register.png` - Document registration form
- `admin-flow.png` - Admin flow overview
- `admin-whitelist.png` - IP whitelist / segment settings

## How to capture locally

```bash
go build -o dcds-server .
./dcds-server -addr 127.0.0.1:8080 -data ./data
```

Open `http://127.0.0.1:8080`, register the first admin account, then take screenshots and save them in this directory.
