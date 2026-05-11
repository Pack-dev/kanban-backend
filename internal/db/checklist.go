package db

import (
	"database/sql"
	"errors"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

// GetChecklistItem fetches a checklist item scoped to user ownership via the
// chain item -> card -> column -> board -> user. ErrNotFound on miss / foreign.
func GetChecklistItem(conn *sql.DB, userID, itemID int64) (*models.ChecklistItem, error) {
	var it models.ChecklistItem
	err := conn.QueryRow(
		`SELECT ci.id, ci.card_id, ci.text, ci.done, ci.position, ci.created_at
		   FROM checklist_items ci
		   JOIN cards    cd  ON cd.id  = ci.card_id
		   JOIN "columns" col ON col.id = cd.column_id
		   JOIN boards   b   ON b.id   = col.board_id
		  WHERE ci.id = ? AND b.user_id = ?`, itemID, userID,
	).Scan(&it.ID, &it.CardID, &it.Text, &it.Done, &it.Position, &it.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// CreateChecklistItem inserts an item under a card the user owns.
func CreateChecklistItem(conn *sql.DB, userID, cardID int64, text string, position float64) (*models.ChecklistItem, error) {
	if _, err := GetCard(conn, userID, cardID); err != nil {
		return nil, err
	}
	now := nowISO()
	res, err := conn.Exec(
		`INSERT INTO checklist_items (card_id, text, done, position, created_at)
		 VALUES (?, ?, 0, ?, ?)`,
		cardID, text, position, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &models.ChecklistItem{
		ID:        id,
		CardID:    cardID,
		Text:      text,
		Done:      0,
		Position:  position,
		CreatedAt: now,
	}, nil
}

// ChecklistItemPatch is the parsed set of optional updates for
// PUT /api/checklist/:id. nil pointers mean "leave alone".
type ChecklistItemPatch struct {
	Text     *string
	Done     *int
	Position *float64
}

// UpdateChecklistItem applies a patch to an item the user owns.
func UpdateChecklistItem(conn *sql.DB, userID, itemID int64, patch ChecklistItemPatch) (*models.ChecklistItem, error) {
	if _, err := GetChecklistItem(conn, userID, itemID); err != nil {
		return nil, err
	}
	sets := []string{}
	args := []any{}
	if patch.Text != nil {
		sets = append(sets, "text = ?")
		args = append(args, *patch.Text)
	}
	if patch.Done != nil {
		sets = append(sets, "done = ?")
		args = append(args, *patch.Done)
	}
	if patch.Position != nil {
		sets = append(sets, "position = ?")
		args = append(args, *patch.Position)
	}
	if len(sets) == 0 {
		// Defensive: handler enforces the empty-body rule, but keep this
		// honest if a future caller bypasses validation.
		return GetChecklistItem(conn, userID, itemID)
	}
	query := `UPDATE checklist_items SET ` + joinSets(sets) + ` WHERE id = ?`
	args = append(args, itemID)
	if _, err := conn.Exec(query, args...); err != nil {
		return nil, err
	}
	return GetChecklistItem(conn, userID, itemID)
}

// DeleteChecklistItem removes an item owned (transitively) by userID.
func DeleteChecklistItem(conn *sql.DB, userID, itemID int64) error {
	if _, err := GetChecklistItem(conn, userID, itemID); err != nil {
		return err
	}
	if _, err := conn.Exec(`DELETE FROM checklist_items WHERE id = ?`, itemID); err != nil {
		return err
	}
	return nil
}

// ListChecklistForCard returns a card's items ordered by position ascending,
// then id (stable tiebreak). Caller has already verified card ownership.
func ListChecklistForCard(conn *sql.DB, cardID int64) ([]models.ChecklistItem, error) {
	rows, err := conn.Query(
		`SELECT id, card_id, text, done, position, created_at
		   FROM checklist_items
		  WHERE card_id = ?
		  ORDER BY position ASC, id ASC`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ChecklistItem, 0)
	for rows.Next() {
		var it models.ChecklistItem
		if err := rows.Scan(&it.ID, &it.CardID, &it.Text, &it.Done, &it.Position, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
