package db

import (
	"database/sql"
	"errors"
	"time"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

// ErrNotFound is returned when a requested resource does not exist or is not
// owned by the requesting user. Per spec §6 we never differentiate between
// "missing" and "not yours".
var ErrNotFound = errors.New("not found")

func nowISO() string { return time.Now().UTC().Format(time.RFC3339) }

// ListBoards returns the boards belonging to userID, ordered by position.
func ListBoards(conn *sql.DB, userID int64) ([]models.Board, error) {
	rows, err := conn.Query(
		`SELECT id, user_id, name, position, created_at, updated_at
		   FROM boards
		  WHERE user_id = ?
		  ORDER BY position ASC, id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.Board, 0)
	for rows.Next() {
		var b models.Board
		if err := rows.Scan(&b.ID, &b.UserID, &b.Name, &b.Position, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CreateBoard inserts a board, auto-assigning position as MAX(position)+1
// (defaulting to 1.0 if the user has no boards yet).
func CreateBoard(conn *sql.DB, userID int64, name string) (*models.Board, error) {
	var maxPos sql.NullFloat64
	if err := conn.QueryRow(`SELECT MAX(position) FROM boards WHERE user_id = ?`, userID).Scan(&maxPos); err != nil {
		return nil, err
	}
	pos := 1.0
	if maxPos.Valid {
		pos = maxPos.Float64 + 1.0
	}
	now := nowISO()
	res, err := conn.Exec(
		`INSERT INTO boards (user_id, name, position, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		userID, name, pos, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &models.Board{
		ID:        id,
		UserID:    userID,
		Name:      name,
		Position:  pos,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// GetBoard returns a single board owned by userID. Returns ErrNotFound if the
// board does not exist or belongs to a different user.
func GetBoard(conn *sql.DB, userID, boardID int64) (*models.Board, error) {
	var b models.Board
	err := conn.QueryRow(
		`SELECT id, user_id, name, position, created_at, updated_at
		   FROM boards
		  WHERE id = ? AND user_id = ?`, boardID, userID,
	).Scan(&b.ID, &b.UserID, &b.Name, &b.Position, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// UpdateBoard patches name and/or position on a board the user owns. At least
// one of name / position must be non-nil; callers are expected to enforce that.
func UpdateBoard(conn *sql.DB, userID, boardID int64, name *string, position *float64) (*models.Board, error) {
	// Verify ownership first so we can return ErrNotFound consistently.
	if _, err := GetBoard(conn, userID, boardID); err != nil {
		return nil, err
	}
	now := nowISO()
	// Build a dynamic UPDATE. Two fields means at most three branches.
	switch {
	case name != nil && position != nil:
		if _, err := conn.Exec(
			`UPDATE boards SET name = ?, position = ?, updated_at = ?
			  WHERE id = ? AND user_id = ?`,
			*name, *position, now, boardID, userID); err != nil {
			return nil, err
		}
	case name != nil:
		if _, err := conn.Exec(
			`UPDATE boards SET name = ?, updated_at = ?
			  WHERE id = ? AND user_id = ?`,
			*name, now, boardID, userID); err != nil {
			return nil, err
		}
	case position != nil:
		if _, err := conn.Exec(
			`UPDATE boards SET position = ?, updated_at = ?
			  WHERE id = ? AND user_id = ?`,
			*position, now, boardID, userID); err != nil {
			return nil, err
		}
	}
	return GetBoard(conn, userID, boardID)
}

// DeleteBoard removes a board the user owns. Cascade handles columns / cards /
// labels / checklist items. ErrNotFound on missing-or-foreign.
func DeleteBoard(conn *sql.DB, userID, boardID int64) error {
	res, err := conn.Exec(
		`DELETE FROM boards WHERE id = ? AND user_id = ?`, boardID, userID)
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

// HydratedBoard is the response shape for `GET /api/boards/:id`. Cards expose
// `labels` and `checklist` as always-present (possibly empty) arrays so the
// frontend never has to nil-check.
type HydratedBoard struct {
	models.Board
	Columns []HydratedColumn `json:"columns"`
	Labels  []models.Label   `json:"labels"`
}

type HydratedColumn struct {
	models.Column
	Cards []HydratedCard `json:"cards"`
}

type HydratedCard struct {
	models.Card
	Labels    []models.Label         `json:"labels"`
	Checklist []models.ChecklistItem `json:"checklist"`
}

// GetHydratedBoard returns the full nested board+columns+cards tree for the
// given board, scoped to userID. Cards now include their attached labels and
// checklist items (T4.3). The board-level `labels` is the full list of labels
// defined on the board, regardless of attachment.
func GetHydratedBoard(conn *sql.DB, userID, boardID int64) (*HydratedBoard, error) {
	board, err := GetBoard(conn, userID, boardID)
	if err != nil {
		return nil, err
	}

	colRows, err := conn.Query(
		`SELECT id, board_id, name, position, created_at, updated_at
		   FROM "columns"
		  WHERE board_id = ?
		  ORDER BY position ASC, id ASC`, boardID)
	if err != nil {
		return nil, err
	}
	defer colRows.Close()

	columns := make([]HydratedColumn, 0)
	colIndex := map[int64]int{}
	for colRows.Next() {
		var c models.Column
		if err := colRows.Scan(&c.ID, &c.BoardID, &c.Name, &c.Position, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		colIndex[c.ID] = len(columns)
		columns = append(columns, HydratedColumn{Column: c, Cards: []HydratedCard{}})
	}
	if err := colRows.Err(); err != nil {
		return nil, err
	}

	// cardIndex points from card_id -> (column index, card index in that column)
	// so we can splice labels/checklist into the right slot after the bulk reads.
	type cardLoc struct{ col, card int }
	cardIndex := map[int64]cardLoc{}

	if len(columns) > 0 {
		cardRows, err := conn.Query(
			`SELECT c.id, c.column_id, c.title, c.description, c.due_date, c.position, c.created_at, c.updated_at
			   FROM cards c
			   JOIN "columns" col ON col.id = c.column_id
			  WHERE col.board_id = ?
			  ORDER BY c.position ASC, c.id ASC`, boardID)
		if err != nil {
			return nil, err
		}
		defer cardRows.Close()
		for cardRows.Next() {
			var cd models.Card
			if err := cardRows.Scan(&cd.ID, &cd.ColumnID, &cd.Title, &cd.Description, &cd.DueDate, &cd.Position, &cd.CreatedAt, &cd.UpdatedAt); err != nil {
				return nil, err
			}
			idx, ok := colIndex[cd.ColumnID]
			if !ok {
				continue
			}
			columns[idx].Cards = append(columns[idx].Cards, HydratedCard{
				Card:      cd,
				Labels:    []models.Label{},
				Checklist: []models.ChecklistItem{},
			})
			cardIndex[cd.ID] = cardLoc{col: idx, card: len(columns[idx].Cards) - 1}
		}
		if err := cardRows.Err(); err != nil {
			return nil, err
		}
	}

	// Board-level labels (top-level array of all labels on this board).
	labels := make([]models.Label, 0)
	labelRows, err := conn.Query(
		`SELECT id, board_id, name, color, created_at
		   FROM labels
		  WHERE board_id = ?
		  ORDER BY id ASC`, boardID)
	if err != nil {
		return nil, err
	}
	defer labelRows.Close()
	for labelRows.Next() {
		var l models.Label
		if err := labelRows.Scan(&l.ID, &l.BoardID, &l.Name, &l.Color, &l.CreatedAt); err != nil {
			return nil, err
		}
		labels = append(labels, l)
	}
	if err := labelRows.Err(); err != nil {
		return nil, err
	}

	// Per-card labels (via card_labels). Only labels on this board can be
	// attached (FK + same-board check at attach time), so we join through
	// columns/board_id to scope the bulk read.
	if len(cardIndex) > 0 {
		clRows, err := conn.Query(
			`SELECT cl.card_id, l.id, l.board_id, l.name, l.color, l.created_at
			   FROM card_labels cl
			   JOIN labels  l   ON l.id = cl.label_id
			   JOIN cards   cd  ON cd.id = cl.card_id
			   JOIN "columns" col ON col.id = cd.column_id
			  WHERE col.board_id = ?
			  ORDER BY l.id ASC`, boardID)
		if err != nil {
			return nil, err
		}
		defer clRows.Close()
		for clRows.Next() {
			var cardID int64
			var l models.Label
			if err := clRows.Scan(&cardID, &l.ID, &l.BoardID, &l.Name, &l.Color, &l.CreatedAt); err != nil {
				return nil, err
			}
			loc, ok := cardIndex[cardID]
			if !ok {
				continue
			}
			columns[loc.col].Cards[loc.card].Labels = append(columns[loc.col].Cards[loc.card].Labels, l)
		}
		if err := clRows.Err(); err != nil {
			return nil, err
		}

		// Per-card checklist items, ordered by position.
		ciRows, err := conn.Query(
			`SELECT ci.id, ci.card_id, ci.text, ci.done, ci.position, ci.created_at
			   FROM checklist_items ci
			   JOIN cards   cd  ON cd.id = ci.card_id
			   JOIN "columns" col ON col.id = cd.column_id
			  WHERE col.board_id = ?
			  ORDER BY ci.position ASC, ci.id ASC`, boardID)
		if err != nil {
			return nil, err
		}
		defer ciRows.Close()
		for ciRows.Next() {
			var it models.ChecklistItem
			if err := ciRows.Scan(&it.ID, &it.CardID, &it.Text, &it.Done, &it.Position, &it.CreatedAt); err != nil {
				return nil, err
			}
			loc, ok := cardIndex[it.CardID]
			if !ok {
				continue
			}
			columns[loc.col].Cards[loc.card].Checklist = append(columns[loc.col].Cards[loc.card].Checklist, it)
		}
		if err := ciRows.Err(); err != nil {
			return nil, err
		}
	}

	return &HydratedBoard{
		Board:   *board,
		Columns: columns,
		Labels:  labels,
	}, nil
}
