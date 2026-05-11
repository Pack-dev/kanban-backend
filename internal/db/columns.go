package db

import (
	"database/sql"
	"errors"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

// GetColumn fetches a column scoped to user ownership. Returns ErrNotFound if
// the column doesn't exist or its board belongs to a different user.
func GetColumn(conn *sql.DB, userID, columnID int64) (*models.Column, error) {
	var c models.Column
	err := conn.QueryRow(
		`SELECT col.id, col.board_id, col.name, col.position, col.created_at, col.updated_at
		   FROM "columns" col
		   JOIN boards b ON b.id = col.board_id
		  WHERE col.id = ? AND b.user_id = ?`, columnID, userID,
	).Scan(&c.ID, &c.BoardID, &c.Name, &c.Position, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateColumn inserts a column under a board owned by userID. Returns
// ErrNotFound if the board doesn't exist or is owned by a different user.
func CreateColumn(conn *sql.DB, userID, boardID int64, name string, position float64) (*models.Column, error) {
	if _, err := GetBoard(conn, userID, boardID); err != nil {
		return nil, err
	}
	now := nowISO()
	res, err := conn.Exec(
		`INSERT INTO "columns" (board_id, name, position, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		boardID, name, position, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &models.Column{
		ID:        id,
		BoardID:   boardID,
		Name:      name,
		Position:  position,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// UpdateColumn patches name and/or position on a column the user owns (via
// board ownership). At least one of name / position must be non-nil.
func UpdateColumn(conn *sql.DB, userID, columnID int64, name *string, position *float64) (*models.Column, error) {
	if _, err := GetColumn(conn, userID, columnID); err != nil {
		return nil, err
	}
	now := nowISO()
	switch {
	case name != nil && position != nil:
		if _, err := conn.Exec(
			`UPDATE "columns" SET name = ?, position = ?, updated_at = ?
			  WHERE id = ?`, *name, *position, now, columnID); err != nil {
			return nil, err
		}
	case name != nil:
		if _, err := conn.Exec(
			`UPDATE "columns" SET name = ?, updated_at = ?
			  WHERE id = ?`, *name, now, columnID); err != nil {
			return nil, err
		}
	case position != nil:
		if _, err := conn.Exec(
			`UPDATE "columns" SET position = ?, updated_at = ?
			  WHERE id = ?`, *position, now, columnID); err != nil {
			return nil, err
		}
	}
	return GetColumn(conn, userID, columnID)
}

// DeleteColumn deletes a column owned (transitively) by userID. Cascade
// removes its cards / card_labels / checklist items.
func DeleteColumn(conn *sql.DB, userID, columnID int64) error {
	// Pre-check ownership: a bare DELETE that joins through boards is awkward
	// in SQLite, and GetColumn keeps the "not found vs not yours" decision in
	// one place.
	if _, err := GetColumn(conn, userID, columnID); err != nil {
		return err
	}
	if _, err := conn.Exec(`DELETE FROM "columns" WHERE id = ?`, columnID); err != nil {
		return err
	}
	return nil
}
