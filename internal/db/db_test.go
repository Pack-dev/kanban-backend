package db

import (
	crand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// openTestDB returns a *sql.DB pinned to a fresh schema in the Postgres
// pointed at by TEST_DATABASE_URL. Each test gets its own schema, so the
// "user-cascade-deletes-everything" test below can run alongside other tests
// without trashing their data. The pool is capped to 1 connection so the
// session-level search_path cannot drift.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; set it to a Postgres URL to run integration tests")
	}

	schema := "test_" + randHex(t, 8)

	setup, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open ctrl: %v", err)
	}
	if _, err := setup.Exec(fmt.Sprintf(`CREATE SCHEMA %q`, schema)); err != nil {
		_ = setup.Close()
		t.Fatalf("create schema: %v", err)
	}
	_ = setup.Close()

	t.Cleanup(func() {
		drop, err := sql.Open("pgx", dsn)
		if err != nil {
			return
		}
		defer drop.Close()
		_, _ = drop.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS %q CASCADE`, schema))
	})

	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open test: %v", err)
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec(fmt.Sprintf(`SET search_path TO %q`, schema)); err != nil {
		_ = conn.Close()
		t.Fatalf("set search_path: %v", err)
	}
	if err := Migrate(conn); err != nil {
		_ = conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func randHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return hex.EncodeToString(b)
}

// TestMigrationIdempotent verifies Migrate() can be called repeatedly without
// error. openTestDB already runs it once; we call Migrate() twice more.
func TestMigrationIdempotent(t *testing.T) {
	conn := openTestDB(t)
	if err := Migrate(conn); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if err := Migrate(conn); err != nil {
		t.Fatalf("third migrate: %v", err)
	}
}

// TestCascadeDeleteFromUser is the load-bearing test for the spec's cascade
// promise. It inserts a user -> board -> column -> card -> checklist item,
// plus a label and a card_labels row, then deletes the user and asserts every
// dependent row in every dependent table is gone.
func TestCascadeDeleteFromUser(t *testing.T) {
	conn := openTestDB(t)

	// 1. Insert a user.
	var userID int64
	if err := conn.QueryRow(
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		"cascade@example.com", "hash",
	).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	// 2. Insert a board for that user.
	var boardID int64
	if err := conn.QueryRow(
		`INSERT INTO boards (user_id, name, position, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		userID, "Board A", 1.0, "2026-05-11T00:00:00Z", "2026-05-11T00:00:00Z",
	).Scan(&boardID); err != nil {
		t.Fatalf("insert board: %v", err)
	}

	// 3. Insert a column. "columns" is quoted because COLUMN is a reserved word.
	var columnID int64
	if err := conn.QueryRow(
		`INSERT INTO "columns" (board_id, name, position, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		boardID, "Todo", 1.0, "2026-05-11T00:00:00Z", "2026-05-11T00:00:00Z",
	).Scan(&columnID); err != nil {
		t.Fatalf("insert column: %v", err)
	}

	// 4. Insert a card.
	var cardID int64
	if err := conn.QueryRow(
		`INSERT INTO cards (column_id, title, description, due_date, position, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		columnID, "Card 1", "desc", nil, 1.0,
		"2026-05-11T00:00:00Z", "2026-05-11T00:00:00Z",
	).Scan(&cardID); err != nil {
		t.Fatalf("insert card: %v", err)
	}

	// 5. Insert a checklist item.
	var checklistID int64
	if err := conn.QueryRow(
		`INSERT INTO checklist_items (card_id, text, done, position, created_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		cardID, "step 1", 0, 1.0, "2026-05-11T00:00:00Z",
	).Scan(&checklistID); err != nil {
		t.Fatalf("insert checklist_item: %v", err)
	}

	// 6. Insert a label.
	var labelID int64
	if err := conn.QueryRow(
		`INSERT INTO labels (board_id, name, color, created_at)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		boardID, "urgent", "label-1", "2026-05-11T00:00:00Z",
	).Scan(&labelID); err != nil {
		t.Fatalf("insert label: %v", err)
	}

	// 7. Attach the label to the card.
	if _, err := conn.Exec(
		`INSERT INTO card_labels (card_id, label_id) VALUES ($1, $2)`,
		cardID, labelID,
	); err != nil {
		t.Fatalf("insert card_label: %v", err)
	}

	// Sanity check: every row exists before delete.
	assertCount(t, conn, `SELECT COUNT(*) FROM users WHERE id = $1`, 1, userID)
	assertCount(t, conn, `SELECT COUNT(*) FROM boards WHERE id = $1`, 1, boardID)
	assertCount(t, conn, `SELECT COUNT(*) FROM "columns" WHERE id = $1`, 1, columnID)
	assertCount(t, conn, `SELECT COUNT(*) FROM cards WHERE id = $1`, 1, cardID)
	assertCount(t, conn, `SELECT COUNT(*) FROM checklist_items WHERE id = $1`, 1, checklistID)
	assertCount(t, conn, `SELECT COUNT(*) FROM labels WHERE id = $1`, 1, labelID)
	assertCount(t, conn, `SELECT COUNT(*) FROM card_labels WHERE card_id = $1 AND label_id = $2`, 1, cardID, labelID)

	// 8. Delete the user. Postgres enforces FKs natively; ON DELETE CASCADE
	//    propagates through boards -> columns -> cards -> checklist_items,
	//    plus labels and card_labels.
	if _, err := conn.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	// 9. Assert every dependent row in every table is gone.
	assertCount(t, conn, `SELECT COUNT(*) FROM users WHERE id = $1`, 0, userID)
	assertCount(t, conn, `SELECT COUNT(*) FROM boards WHERE id = $1`, 0, boardID)
	assertCount(t, conn, `SELECT COUNT(*) FROM "columns" WHERE id = $1`, 0, columnID)
	assertCount(t, conn, `SELECT COUNT(*) FROM cards WHERE id = $1`, 0, cardID)
	assertCount(t, conn, `SELECT COUNT(*) FROM checklist_items WHERE id = $1`, 0, checklistID)
	assertCount(t, conn, `SELECT COUNT(*) FROM labels WHERE id = $1`, 0, labelID)
	assertCount(t, conn, `SELECT COUNT(*) FROM card_labels WHERE card_id = $1 AND label_id = $2`, 0, cardID, labelID)

	// Belt-and-suspenders: also confirm there are zero rows globally in each
	// dependent table within this schema.
	assertCount(t, conn, `SELECT COUNT(*) FROM boards`, 0)
	assertCount(t, conn, `SELECT COUNT(*) FROM "columns"`, 0)
	assertCount(t, conn, `SELECT COUNT(*) FROM cards`, 0)
	assertCount(t, conn, `SELECT COUNT(*) FROM checklist_items`, 0)
	assertCount(t, conn, `SELECT COUNT(*) FROM labels`, 0)
	assertCount(t, conn, `SELECT COUNT(*) FROM card_labels`, 0)
}

func assertCount(t *testing.T, conn *sql.DB, query string, want int, args ...any) {
	t.Helper()
	var got int
	if err := conn.QueryRow(query, args...).Scan(&got); err != nil {
		t.Fatalf("count query %q: %v", query, err)
	}
	if got != want {
		t.Fatalf("count mismatch for %q args=%v: got %d, want %d", query, args, got, want)
	}
}
