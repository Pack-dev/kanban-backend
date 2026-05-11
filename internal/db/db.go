package db

import (
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Open dials the Postgres DSN (e.g. `postgres://user:pw@host:5432/dbname?sslmode=disable`)
// and runs the idempotent migration once. Used by both prod (cmd/server) and tests.
func Open(dsn string) (*sql.DB, error) {
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := conn.Ping(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if err := Migrate(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return conn, nil
}

// Migrate runs the idempotent DDL against conn. Exported so tests can call it
// after pinning a search_path to an isolated schema.
func Migrate(conn *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id BIGSERIAL PRIMARY KEY,
			email TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'user',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS boards (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			position DOUBLE PRECISION NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS "columns" (
			id BIGSERIAL PRIMARY KEY,
			board_id BIGINT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			position DOUBLE PRECISION NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS cards (
			id BIGSERIAL PRIMARY KEY,
			column_id BIGINT NOT NULL REFERENCES "columns"(id) ON DELETE CASCADE,
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			due_date TEXT NULL,
			position DOUBLE PRECISION NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS labels (
			id BIGSERIAL PRIMARY KEY,
			board_id BIGINT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			color TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS card_labels (
			card_id BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
			label_id BIGINT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
			PRIMARY KEY (card_id, label_id)
		)`,
		`CREATE TABLE IF NOT EXISTS checklist_items (
			id BIGSERIAL PRIMARY KEY,
			card_id BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
			text TEXT NOT NULL,
			done INTEGER NOT NULL DEFAULT 0,
			position DOUBLE PRECISION NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_boards_user_id    ON boards(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_columns_board_id  ON "columns"(board_id)`,
		`CREATE INDEX IF NOT EXISTS idx_cards_column_id   ON cards(column_id)`,
		`CREATE INDEX IF NOT EXISTS idx_labels_board_id   ON labels(board_id)`,
		`CREATE INDEX IF NOT EXISTS idx_checklist_card_id ON checklist_items(card_id)`,
		// Postgres supports `IF NOT EXISTS` on ADD COLUMN since 9.6, so we don't
		// need the SQLite-style "duplicate column" tolerance any more.
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'user'`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			return err
		}
	}
	return nil
}
