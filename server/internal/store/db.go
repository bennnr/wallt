package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	_ "modernc.org/sqlite"
)

type DB struct {
	*sql.DB
	Path string
}

func Open(path string) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve db path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	q := u.Query()
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	u.RawQuery = q.Encode()

	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(0)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	d := &DB{DB: db, Path: abs}
	if err := d.applyPragmas(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return d, nil
}

func (d *DB) applyPragmas(ctx context.Context) error {
	for _, p := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
	} {
		if _, err := d.ExecContext(ctx, p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

func (d *DB) Migrate(ctx context.Context) error {
	for _, stmt := range schemaStatements {
		if _, err := d.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	if _, err := d.ExecContext(ctx, `ALTER TABLE budgets ADD COLUMN percent_bp INTEGER NOT NULL DEFAULT 0`); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return fmt.Errorf("migrate budgets percent_bp: %w", err)
	}
	return nil
}

func (d *DB) EnsureAdmin(ctx context.Context, email, password, name string) (bool, error) {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(password) == "" {
		return false, fmt.Errorf("admin email and password are required")
	}
	var count int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return false, fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return false, nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, fmt.Errorf("hash admin password: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = d.ExecContext(ctx,
		`INSERT INTO users (email, name, password_hash, role, created_at) VALUES (?, ?, ?, 'owner', ?)`,
		strings.ToLower(strings.TrimSpace(email)), strings.TrimSpace(name), string(hash), now)
	if err != nil {
		return false, fmt.Errorf("create admin: %w", err)
	}
	return true, nil
}

func (d *DB) UserByEmail(ctx context.Context, email string) (User, string, error) {
	var u User
	var hash string
	err := d.QueryRowContext(ctx,
		`SELECT id, email, name, role, created_at, password_hash FROM users WHERE lower(email) = lower(?)`,
		strings.TrimSpace(email)).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.CreatedAt, &hash)
	if err != nil {
		return User{}, "", err
	}
	return u, hash, nil
}

func (d *DB) UserByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := d.QueryRowContext(ctx,
		`SELECT id, email, name, role, created_at FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.CreatedAt)
	return u, err
}

func (d *DB) Audit(ctx context.Context, userID *int64, entry AuditEntry) error {
	var uid any
	if userID != nil {
		uid = *userID
	}
	_, err := d.ExecContext(ctx,
		`INSERT INTO audit_log (user_id, action, entity, entity_id, detail, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		uid, entry.Action, entry.Entity, entry.EntityID, entry.Detail, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (d *DB) Meta(ctx context.Context, key string) (string, error) {
	var value string
	err := d.QueryRowContext(ctx, `SELECT value FROM app_meta WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

func (d *DB) SetMeta(ctx context.Context, key, value string) error {
	_, err := d.ExecContext(ctx,
		`INSERT INTO app_meta (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'owner',
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS accounts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		institution TEXT NOT NULL DEFAULT '',
		color TEXT NOT NULL DEFAULT '',
		initial_balance INTEGER NOT NULL DEFAULT 0,
		goal_amount INTEGER NOT NULL DEFAULT 0,
		archived INTEGER NOT NULL DEFAULT 0,
		sort_order INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_name ON accounts(lower(name))`,
	`CREATE TABLE IF NOT EXISTS categories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		group_name TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		icon TEXT NOT NULL DEFAULT '',
		color TEXT NOT NULL DEFAULT '',
		archived INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_categories_kind_name ON categories(kind, lower(name))`,
	`CREATE TABLE IF NOT EXISTS attachments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		stored_name TEXT NOT NULL UNIQUE,
		original_name TEXT NOT NULL,
		mime TEXT NOT NULL,
		size INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS transactions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		type TEXT NOT NULL,
		date TEXT NOT NULL,
		amount INTEGER NOT NULL CHECK (amount > 0),
		account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
		to_account_id INTEGER REFERENCES accounts(id) ON DELETE RESTRICT,
		category_id INTEGER REFERENCES categories(id) ON DELETE SET NULL,
		note TEXT NOT NULL DEFAULT '',
		merchant TEXT NOT NULL DEFAULT '',
		attachment_id INTEGER REFERENCES attachments(id) ON DELETE SET NULL,
		source TEXT NOT NULL DEFAULT '',
		external_id TEXT,
		batch_id TEXT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_transactions_date ON transactions(date)`,
	`CREATE INDEX IF NOT EXISTS idx_transactions_account ON transactions(account_id)`,
	`CREATE INDEX IF NOT EXISTS idx_transactions_to_account ON transactions(to_account_id)`,
	`CREATE INDEX IF NOT EXISTS idx_transactions_category ON transactions(category_id)`,
	`CREATE INDEX IF NOT EXISTS idx_transactions_type ON transactions(type)`,
	`CREATE INDEX IF NOT EXISTS idx_transactions_batch ON transactions(batch_id)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_transactions_external ON transactions(external_id) WHERE external_id IS NOT NULL AND external_id <> ''`,
	`CREATE TABLE IF NOT EXISTS day_notes (
		date TEXT PRIMARY KEY,
		note TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS budgets (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		month TEXT NOT NULL,
		category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
		amount INTEGER NOT NULL DEFAULT 0,
		percent_bp INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		UNIQUE(month, category_id)
	)`,
	`CREATE TABLE IF NOT EXISTS bills (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		amount INTEGER NOT NULL DEFAULT 0,
		category_id INTEGER REFERENCES categories(id) ON DELETE SET NULL,
		account_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
		due_day INTEGER NOT NULL DEFAULT 1,
		recurrence TEXT NOT NULL DEFAULT 'monthly',
		active INTEGER NOT NULL DEFAULT 1,
		notes TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS bill_payments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		bill_id INTEGER NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
		month TEXT NOT NULL,
		amount INTEGER NOT NULL,
		paid_at TEXT NOT NULL,
		transaction_id INTEGER REFERENCES transactions(id) ON DELETE SET NULL,
		created_at TEXT NOT NULL,
		UNIQUE(bill_id, month)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_bill_payments_month ON bill_payments(month)`,
	`CREATE TABLE IF NOT EXISTS allocation_rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		value INTEGER NOT NULL,
		target_account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
		priority INTEGER NOT NULL DEFAULT 0,
		active INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS drafts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'pending',
		raw_text TEXT NOT NULL DEFAULT '',
		confidence REAL NOT NULL DEFAULT 0,
		attachment_id INTEGER REFERENCES attachments(id) ON DELETE SET NULL,
		created_at TEXT NOT NULL,
		approved_at TEXT,
		batch_id TEXT
	)`,
	`CREATE INDEX IF NOT EXISTS idx_drafts_status ON drafts(status)`,
	`CREATE TABLE IF NOT EXISTS draft_rows (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		draft_id INTEGER NOT NULL REFERENCES drafts(id) ON DELETE CASCADE,
		date TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		amount INTEGER NOT NULL DEFAULT 0,
		direction TEXT NOT NULL DEFAULT 'out',
		category_id INTEGER REFERENCES categories(id) ON DELETE SET NULL,
		account_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
		confidence REAL NOT NULL DEFAULT 0,
		selected INTEGER NOT NULL DEFAULT 1,
		transaction_id INTEGER REFERENCES transactions(id) ON DELETE SET NULL,
		sort_order INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_draft_rows_draft ON draft_rows(draft_id)`,
	`CREATE TABLE IF NOT EXISTS telegram_links (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		telegram_user_id INTEGER NOT NULL UNIQUE,
		chat_id INTEGER NOT NULL DEFAULT 0,
		username TEXT NOT NULL DEFAULT '',
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS link_codes (
		code TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		expires_at TEXT NOT NULL,
		used_at TEXT,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS audit_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
		action TEXT NOT NULL,
		entity TEXT NOT NULL,
		entity_id INTEGER NOT NULL DEFAULT 0,
		detail TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_log(created_at)`,
	`CREATE TABLE IF NOT EXISTS import_batches (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		batch_id TEXT NOT NULL,
		source TEXT NOT NULL,
		row_count INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS app_meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
}
