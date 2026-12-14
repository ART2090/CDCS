package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"CDCS/internal/model"

	_ "modernc.org/sqlite"
)

var DB *sql.DB

func Init(dataDir string) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	path := filepath.Join(dataDir, "system.db")
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	conn.SetMaxOpenConns(1)
	if err := conn.Ping(); err != nil {
		return err
	}
	DB = conn
	return migrate()
}

func migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			real_name TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT 'user',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL,
			ip TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			expires_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS ip_whitelist (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ip TEXT NOT NULL UNIQUE,
			user_id INTEGER,
			remark TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS issuing_units (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS documents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			doc_no TEXT NOT NULL,
			issue_year TEXT NOT NULL,
			issue_seq TEXT NOT NULL,
			title TEXT NOT NULL,
			classification TEXT NOT NULL,
			class_years INTEGER NOT NULL DEFAULT 0,
			issuing_unit TEXT NOT NULL,
			receive_date TEXT NOT NULL,
			copies INTEGER NOT NULL DEFAULT 1,
			copy_no INTEGER NOT NULL DEFAULT 1,
			notes TEXT NOT NULL DEFAULT '',
			created_by INTEGER NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS transfers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			doc_id INTEGER NOT NULL,
			from_user_id INTEGER,
			to_user_id INTEGER,
			action TEXT NOT NULL,
			status TEXT NOT NULL,
			remark TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS archives (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			archive_no TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT '待移交',
			archived_by INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			completed_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS archive_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			archive_id INTEGER NOT NULL,
			document_id INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			actor_user_id INTEGER NOT NULL,
			action TEXT NOT NULL,
			target_desc TEXT NOT NULL DEFAULT '',
			ip TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS allowed_segments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			cidr TEXT NOT NULL UNIQUE,
			note TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_documents_doc_no ON documents(doc_no)`,
		`CREATE INDEX IF NOT EXISTS idx_documents_title ON documents(title)`,
		`CREATE INDEX IF NOT EXISTS idx_transfers_doc ON transfers(doc_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ip_whitelist_ip ON ip_whitelist(ip)`,
	}
	for _, s := range stmts {
		if _, err := DB.Exec(s); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// 兼容已存在的旧库：documents 缺 class_years 列时补充（默认 0 = 未选密级年份）
	if err := addColumnIfMissing("documents", "class_years", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("migrate add class_years: %w", err)
	}
	if err := seedSegments(); err != nil {
		return fmt.Errorf("migrate seedSegments: %w", err)
	}
	return nil
}

// addColumnIfMissing 在指定表缺少某列时执行 ALTER TABLE ADD COLUMN。
func addColumnIfMissing(table, column, decl string) error {
	rows, err := DB.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = DB.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + decl)
	return err
}

// seedSegments 首次建表时写入默认的登录/注册页可访问网段。
// 即使全部被管理员删除，代码层的 IsLoopback 仍保证 127.0.0.1 本机可用，不会锁死。
func seedSegments() error {
	var n int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM allowed_segments`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for _, c := range []string{
		"127.0.0.1/32",
	} {
		if _, err := DB.Exec(`INSERT INTO allowed_segments(cidr, note, created_at) VALUES(?,?,?)`,
			c, "初始默认", model.Now()); err != nil {
			return err
		}
	}
	return nil
}
