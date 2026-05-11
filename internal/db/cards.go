package db

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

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
		  WHERE cd.id = $1 AND b.user_id = $2`, cardID, userID,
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
	var id int64
	if err := conn.QueryRow(
		`INSERT INTO cards (column_id, title, description, due_date, position, created_at, updated_at)
		 VALUES ($1, $2, '', NULL, $3, $4, $5)
		 RETURNING id`,
		columnID, title, position, now, now).Scan(&id); err != nil {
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
			target, err := GetColumn(conn, userID, *patch.ColumnID)
			if err != nil {
				return nil, err
			}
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
	sb := newSetBuilder()
	sb.add("updated_at", now)
	if patch.Title != nil {
		sb.add("title", *patch.Title)
	}
	if patch.Description != nil {
		sb.add("description", *patch.Description)
	}
	if patch.HasDueDate {
		if patch.DueDate == nil {
			sb.add("due_date", nil)
		} else {
			sb.add("due_date", *patch.DueDate)
		}
	}
	if patch.Position != nil {
		sb.add("position", *patch.Position)
	}
	if patch.ColumnID != nil {
		sb.add("column_id", *patch.ColumnID)
	}

	query := fmt.Sprintf(`UPDATE cards SET %s WHERE id = $%d`, sb.clause(), sb.nextIdx())
	args := append(sb.args, cardID)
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
	if _, err := conn.Exec(`DELETE FROM cards WHERE id = $1`, cardID); err != nil {
		return err
	}
	return nil
}

// setBuilder accumulates `col = $N` clauses for dynamic Postgres UPDATEs. The
// Nth call to add() gets $N as its placeholder; clause() joins them with ", "
// and nextIdx() returns the position for the next placeholder (typically the
// WHERE clause's id binding).
type setBuilder struct {
	parts []string
	args  []any
}

func newSetBuilder() *setBuilder { return &setBuilder{} }

func (s *setBuilder) add(col string, val any) {
	s.args = append(s.args, val)
	s.parts = append(s.parts, fmt.Sprintf("%s = $%d", col, len(s.args)))
}

func (s *setBuilder) clause() string { return strings.Join(s.parts, ", ") }

func (s *setBuilder) nextIdx() int { return len(s.args) + 1 }
