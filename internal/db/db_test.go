package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// openTestDB opens a fresh SQLite DB in a per-test temp directory using the
// production Open (so migrations and the foreign_keys(1) DSN pragma run).
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// TestMigrationIdempotent verifies migrate() can be called repeatedly without
// error. Open already runs it once; we call migrate() directly to confirm a
// second pass is a no-op.
func TestMigrationIdempotent(t *testing.T) {
	conn := openTestDB(t)
	if err := migrate(conn); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if err := migrate(conn); err != nil {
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
	userRes, err := conn.Exec(
		`INSERT INTO users (email, password_hash) VALUES (?, ?)`,
		"cascade@example.com", "hash",
	)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	userID, err := userRes.LastInsertId()
	if err != nil {
		t.Fatalf("user last id: %v", err)
	}

	// 2. Insert a board for that user.
	boardRes, err := conn.Exec(
		`INSERT INTO boards (user_id, name, position, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		userID, "Board A", 1.0, "2026-05-11T00:00:00Z", "2026-05-11T00:00:00Z",
	)
	if err != nil {
		t.Fatalf("insert board: %v", err)
	}
	boardID, err := boardRes.LastInsertId()
	if err != nil {
		t.Fatalf("board last id: %v", err)
	}

	// 3. Insert a column for that board. Note: "columns" is quoted because
	//    SQLite treats COLUMN as a reserved keyword in some contexts.
	colRes, err := conn.Exec(
		`INSERT INTO "columns" (board_id, name, position, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		boardID, "Todo", 1.0, "2026-05-11T00:00:00Z", "2026-05-11T00:00:00Z",
	)
	if err != nil {
		t.Fatalf("insert column: %v", err)
	}
	columnID, err := colRes.LastInsertId()
	if err != nil {
		t.Fatalf("column last id: %v", err)
	}

	// 4. Insert a card in that column.
	cardRes, err := conn.Exec(
		`INSERT INTO cards (column_id, title, description, due_date, position, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		columnID, "Card 1", "desc", nil, 1.0,
		"2026-05-11T00:00:00Z", "2026-05-11T00:00:00Z",
	)
	if err != nil {
		t.Fatalf("insert card: %v", err)
	}
	cardID, err := cardRes.LastInsertId()
	if err != nil {
		t.Fatalf("card last id: %v", err)
	}

	// 5. Insert a checklist item for that card.
	chkRes, err := conn.Exec(
		`INSERT INTO checklist_items (card_id, text, done, position, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		cardID, "step 1", 0, 1.0, "2026-05-11T00:00:00Z",
	)
	if err != nil {
		t.Fatalf("insert checklist_item: %v", err)
	}
	checklistID, err := chkRes.LastInsertId()
	if err != nil {
		t.Fatalf("checklist last id: %v", err)
	}

	// 6. Insert a label for the board.
	labelRes, err := conn.Exec(
		`INSERT INTO labels (board_id, name, color, created_at)
		 VALUES (?, ?, ?, ?)`,
		boardID, "urgent", "label-1", "2026-05-11T00:00:00Z",
	)
	if err != nil {
		t.Fatalf("insert label: %v", err)
	}
	labelID, err := labelRes.LastInsertId()
	if err != nil {
		t.Fatalf("label last id: %v", err)
	}

	// 7. Attach the label to the card via card_labels.
	if _, err := conn.Exec(
		`INSERT INTO card_labels (card_id, label_id) VALUES (?, ?)`,
		cardID, labelID,
	); err != nil {
		t.Fatalf("insert card_label: %v", err)
	}

	// Sanity check: every row exists before delete.
	assertCount(t, conn, "SELECT COUNT(*) FROM users WHERE id = ?", 1, userID)
	assertCount(t, conn, "SELECT COUNT(*) FROM boards WHERE id = ?", 1, boardID)
	assertCount(t, conn, `SELECT COUNT(*) FROM "columns" WHERE id = ?`, 1, columnID)
	assertCount(t, conn, "SELECT COUNT(*) FROM cards WHERE id = ?", 1, cardID)
	assertCount(t, conn, "SELECT COUNT(*) FROM checklist_items WHERE id = ?", 1, checklistID)
	assertCount(t, conn, "SELECT COUNT(*) FROM labels WHERE id = ?", 1, labelID)
	assertCount(t, conn, "SELECT COUNT(*) FROM card_labels WHERE card_id = ? AND label_id = ?", 1, cardID, labelID)

	// 8. Delete the user. With foreign_keys=1 + ON DELETE CASCADE, the entire
	//    chain (board, columns, cards, checklist_items, labels, card_labels)
	//    should disappear.
	if _, err := conn.Exec(`DELETE FROM users WHERE id = ?`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	// 9. Assert every dependent row in every table is gone.
	assertCount(t, conn, "SELECT COUNT(*) FROM users WHERE id = ?", 0, userID)
	assertCount(t, conn, "SELECT COUNT(*) FROM boards WHERE id = ?", 0, boardID)
	assertCount(t, conn, `SELECT COUNT(*) FROM "columns" WHERE id = ?`, 0, columnID)
	assertCount(t, conn, "SELECT COUNT(*) FROM cards WHERE id = ?", 0, cardID)
	assertCount(t, conn, "SELECT COUNT(*) FROM checklist_items WHERE id = ?", 0, checklistID)
	assertCount(t, conn, "SELECT COUNT(*) FROM labels WHERE id = ?", 0, labelID)
	assertCount(t, conn, "SELECT COUNT(*) FROM card_labels WHERE card_id = ? AND label_id = ?", 0, cardID, labelID)

	// Belt-and-suspenders: also confirm there are zero rows globally in each
	// dependent table — guards against a future regression where we accidentally
	// leave orphan rows.
	assertCount(t, conn, "SELECT COUNT(*) FROM boards", 0)
	assertCount(t, conn, `SELECT COUNT(*) FROM "columns"`, 0)
	assertCount(t, conn, "SELECT COUNT(*) FROM cards", 0)
	assertCount(t, conn, "SELECT COUNT(*) FROM checklist_items", 0)
	assertCount(t, conn, "SELECT COUNT(*) FROM labels", 0)
	assertCount(t, conn, "SELECT COUNT(*) FROM card_labels", 0)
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
