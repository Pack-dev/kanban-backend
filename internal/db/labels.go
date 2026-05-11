package db

import (
	"database/sql"
	"errors"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

// ErrInvalidColor is returned when a label color is not one of label-1..label-8.
// Handlers translate this to a 400 (color is the only field with an enum
// constraint at the DB layer — everything else is a 404 / 500 affair).
var ErrInvalidColor = errors.New("invalid color")

// ValidLabelColors is the closed enum allowed on the wire (spec §6).
var ValidLabelColors = map[string]struct{}{
	"label-1": {}, "label-2": {}, "label-3": {}, "label-4": {},
	"label-5": {}, "label-6": {}, "label-7": {}, "label-8": {},
}

// IsValidLabelColor reports whether c is one of the eight palette tokens.
func IsValidLabelColor(c string) bool {
	_, ok := ValidLabelColors[c]
	return ok
}

// GetLabel returns a label scoped to user ownership (via the board it belongs
// to). ErrNotFound on missing-or-foreign.
func GetLabel(conn *sql.DB, userID, labelID int64) (*models.Label, error) {
	var l models.Label
	err := conn.QueryRow(
		`SELECT l.id, l.board_id, l.name, l.color, l.created_at
		   FROM labels l
		   JOIN boards b ON b.id = l.board_id
		  WHERE l.id = ? AND b.user_id = ?`, labelID, userID,
	).Scan(&l.ID, &l.BoardID, &l.Name, &l.Color, &l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// CreateLabel inserts a label under a board the user owns. Validates color
// against the closed enum; returns ErrInvalidColor (400) on miss.
func CreateLabel(conn *sql.DB, userID, boardID int64, name, color string) (*models.Label, error) {
	if !IsValidLabelColor(color) {
		return nil, ErrInvalidColor
	}
	if _, err := GetBoard(conn, userID, boardID); err != nil {
		return nil, err
	}
	now := nowISO()
	res, err := conn.Exec(
		`INSERT INTO labels (board_id, name, color, created_at)
		 VALUES (?, ?, ?, ?)`,
		boardID, name, color, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &models.Label{
		ID:        id,
		BoardID:   boardID,
		Name:      name,
		Color:     color,
		CreatedAt: now,
	}, nil
}

// UpdateLabel patches name and/or color. At least one must be non-nil
// (callers enforce the empty-body rule). Color, when supplied, is validated
// against the closed enum.
func UpdateLabel(conn *sql.DB, userID, labelID int64, name, color *string) (*models.Label, error) {
	if color != nil && !IsValidLabelColor(*color) {
		return nil, ErrInvalidColor
	}
	if _, err := GetLabel(conn, userID, labelID); err != nil {
		return nil, err
	}
	switch {
	case name != nil && color != nil:
		if _, err := conn.Exec(
			`UPDATE labels SET name = ?, color = ? WHERE id = ?`,
			*name, *color, labelID); err != nil {
			return nil, err
		}
	case name != nil:
		if _, err := conn.Exec(
			`UPDATE labels SET name = ? WHERE id = ?`,
			*name, labelID); err != nil {
			return nil, err
		}
	case color != nil:
		if _, err := conn.Exec(
			`UPDATE labels SET color = ? WHERE id = ?`,
			*color, labelID); err != nil {
			return nil, err
		}
	}
	return GetLabel(conn, userID, labelID)
}

// DeleteLabel removes a label the user owns. Cascade clears its card_labels.
func DeleteLabel(conn *sql.DB, userID, labelID int64) error {
	if _, err := GetLabel(conn, userID, labelID); err != nil {
		return err
	}
	if _, err := conn.Exec(`DELETE FROM labels WHERE id = ?`, labelID); err != nil {
		return err
	}
	return nil
}

// AttachLabel inserts into card_labels. Verifies the card and the label both
// belong to the user AND share the same board (spec §6 cross-board rule).
// Cross-board (even same user) → ErrNotFound.
//
// Idempotency: re-attaching an already-attached label is a no-op success
// (200 ok). Rationale: drag-drop / optimistic-UI clients may retry on transient
// failures; surfacing 409 there would just force extra error-handling for a
// state the caller already wanted.
func AttachLabel(conn *sql.DB, userID, cardID, labelID int64) error {
	card, err := GetCard(conn, userID, cardID)
	if err != nil {
		return err
	}
	label, err := GetLabel(conn, userID, labelID)
	if err != nil {
		return err
	}
	// Look up the card's column to compare board_ids. Both lookups are already
	// user-scoped so this is safe.
	col, err := GetColumn(conn, userID, card.ColumnID)
	if err != nil {
		return err
	}
	if col.BoardID != label.BoardID {
		return ErrNotFound
	}
	// INSERT OR IGNORE so a duplicate (card_id, label_id) pair is a no-op.
	if _, err := conn.Exec(
		`INSERT OR IGNORE INTO card_labels (card_id, label_id) VALUES (?, ?)`,
		cardID, labelID); err != nil {
		return err
	}
	return nil
}

// DetachLabel removes a card_labels row. Both the card and the label must be
// owned by the user; the pair must exist; cross-board pairing returns
// ErrNotFound (it can't, in practice, but the check is defensive). Missing
// pair → ErrNotFound.
func DetachLabel(conn *sql.DB, userID, cardID, labelID int64) error {
	card, err := GetCard(conn, userID, cardID)
	if err != nil {
		return err
	}
	label, err := GetLabel(conn, userID, labelID)
	if err != nil {
		return err
	}
	col, err := GetColumn(conn, userID, card.ColumnID)
	if err != nil {
		return err
	}
	if col.BoardID != label.BoardID {
		return ErrNotFound
	}
	res, err := conn.Exec(
		`DELETE FROM card_labels WHERE card_id = ? AND label_id = ?`,
		cardID, labelID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListLabelsForCard returns the labels attached to a card (used by the
// hydrated GET). Caller is expected to have already verified card ownership.
func ListLabelsForCard(conn *sql.DB, cardID int64) ([]models.Label, error) {
	rows, err := conn.Query(
		`SELECT l.id, l.board_id, l.name, l.color, l.created_at
		   FROM labels l
		   JOIN card_labels cl ON cl.label_id = l.id
		  WHERE cl.card_id = ?
		  ORDER BY l.id ASC`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.Label, 0)
	for rows.Next() {
		var l models.Label
		if err := rows.Scan(&l.ID, &l.BoardID, &l.Name, &l.Color, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
