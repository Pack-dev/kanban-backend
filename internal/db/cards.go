package db

import (
	"database/sql"
	"errors"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

// GetCard fetches a card scoped to user ownership. Returns ErrNotFound if the
// card doesn't exist or its column's board belongs to a different user.
func GetCard(conn *sql.DB, userID, cardID int64) (*models.Card, error) {
	var c models.Card
	err := conn.QueryRow(
		`SELECT cd.id, cd.column_id, cd.title, cd.description, cd.due_date, cd.position, cd.created_at, cd.updated_at
		   FROM cards cd
		   JOIN "columns" col ON col.id = cd.column_id
		   JOIN boards b      ON b.id = col.board_id
		  WHERE cd.id = ? AND b.user_id = ?`, cardID, userID,
	).Scan(&c.ID, &c.ColumnID, &c.Title, &c.Description, &c.DueDate, &c.Position, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateCard inserts a card under a column the user owns. ErrNotFound if the
// column doesn't exist or its board belongs to a different user.
func CreateCard(conn *sql.DB, userID, columnID int64, title string, position float64) (*models.Card, error) {
	if _, err := GetColumn(conn, userID, columnID); err != nil {
		return nil, err
	}
	now := nowISO()
	res, err := conn.Exec(
		`INSERT INTO cards (column_id, title, description, due_date, position, created_at, updated_at)
		 VALUES (?, ?, '', NULL, ?, ?, ?)`,
		columnID, title, position, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &models.Card{
		ID:        id,
		ColumnID:  columnID,
		Title:     title,
		Position:  position,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// CardPatch is the parsed set of optional updates for PUT /api/cards/:id. Any
// field set to non-nil means "update to this value"; nil means "leave alone".
// HasDueDate=true with DueDate=nil means "clear the due date".
type CardPatch struct {
	Title       *string
	Description *string
	DueDate     *string
	HasDueDate  bool // present in body, distinguishes nil-clear from absent-skip
	Position    *float64
	ColumnID    *int64
}

// UpdateCard applies a patch to a card. Ownership is enforced via GetCard.
// When ColumnID is supplied the target column must (a) be owned by userID and
// (b) live on the same board as the card's *current* column. Either failure
// surfaces as ErrNotFound — never 400, never 403 (spec §6 cross-board rule).
func UpdateCard(conn *sql.DB, userID, cardID int64, patch CardPatch) (*models.Card, error) {
	card, err := GetCard(conn, userID, cardID)
	if err != nil {
		return nil, err
	}

	if patch.ColumnID != nil {
		if *patch.ColumnID != card.ColumnID {
			// Look up the target column scoped to the user.
			target, err := GetColumn(conn, userID, *patch.ColumnID)
			if err != nil {
				return nil, err
			}
			// And the card's current column (to compare board_id).
			current, err := GetColumn(conn, userID, card.ColumnID)
			if err != nil {
				return nil, err
			}
			if target.BoardID != current.BoardID {
				return nil, ErrNotFound
			}
		}
	}

	now := nowISO()
	// Build the UPDATE dynamically. We always bump updated_at so callers can
	// rely on it monotonically advancing.
	sets := []string{"updated_at = ?"}
	args := []any{now}
	if patch.Title != nil {
		sets = append(sets, "title = ?")
		args = append(args, *patch.Title)
	}
	if patch.Description != nil {
		sets = append(sets, "description = ?")
		args = append(args, *patch.Description)
	}
	if patch.HasDueDate {
		sets = append(sets, "due_date = ?")
		if patch.DueDate == nil {
			args = append(args, nil)
		} else {
			args = append(args, *patch.DueDate)
		}
	}
	if patch.Position != nil {
		sets = append(sets, "position = ?")
		args = append(args, *patch.Position)
	}
	if patch.ColumnID != nil {
		sets = append(sets, "column_id = ?")
		args = append(args, *patch.ColumnID)
	}

	query := `UPDATE cards SET ` + joinSets(sets) + ` WHERE id = ?`
	args = append(args, cardID)
	if _, err := conn.Exec(query, args...); err != nil {
		return nil, err
	}
	return GetCard(conn, userID, cardID)
}

// DeleteCard deletes a card owned (transitively) by userID.
func DeleteCard(conn *sql.DB, userID, cardID int64) error {
	if _, err := GetCard(conn, userID, cardID); err != nil {
		return err
	}
	if _, err := conn.Exec(`DELETE FROM cards WHERE id = ?`, cardID); err != nil {
		return err
	}
	return nil
}

func joinSets(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}
