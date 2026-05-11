package handlers

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

type AdminHandler struct {
	DB *sql.DB
}

type adminUserRow struct {
	ID         int64     `json:"id"`
	Email      string    `json:"email"`
	Role       string    `json:"role"`
	// users.created_at is a TIMESTAMPTZ (DEFAULT NOW()) in Postgres; pgx scans
	// it as time.Time and we let encoding/json emit RFC3339 (ISO 8601). That's
	// the spec's wire-format for timestamps. The other tables keep TEXT created_at
	// because the application explicitly assigns nowISO() on INSERT.
	CreatedAt  time.Time `json:"created_at"`
	BoardCount int       `json:"board_count"`
}

// ListUsers returns every user in the system with a board count.
func (h *AdminHandler) ListUsers(c *gin.Context) {
	rows, err := h.DB.Query(
		`SELECT u.id, u.email, u.role, u.created_at,
		        (SELECT COUNT(*) FROM boards b WHERE b.user_id = u.id) AS board_count
		   FROM users u
		  ORDER BY u.id ASC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lookup failed"})
		return
	}
	defer rows.Close()

	users := []adminUserRow{}
	for rows.Next() {
		var u adminUserRow
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.CreatedAt, &u.BoardCount); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "scan failed"})
			return
		}
		users = append(users, u)
	}
	c.JSON(http.StatusOK, gin.H{"users": users})
}

type setRoleReq struct {
	Role string `json:"role"`
}

// SetRole changes a target user's role. An admin cannot demote themselves —
// that would risk locking the system out of admin access.
func (h *AdminHandler) SetRole(c *gin.Context) {
	targetID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in setRoleReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if !models.IsValidRole(in.Role) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role must be 'admin' or 'user'"})
		return
	}

	actorID, _ := c.Get("userID")
	if id, ok := actorID.(int64); ok && id == targetID && in.Role != models.RoleAdmin {
		c.JSON(http.StatusBadRequest, gin.H{"error": "admins cannot demote themselves"})
		return
	}

	res, err := h.DB.Exec(`UPDATE users SET role = $1 WHERE id = $2`, in.Role, targetID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "update failed"})
		return
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "id": targetID, "role": in.Role})
}

// DeleteUser removes a user and cascades through their boards/columns/cards.
// An admin cannot delete themselves (mirrors the demote-self guard).
func (h *AdminHandler) DeleteUser(c *gin.Context) {
	targetID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	actorID, _ := c.Get("userID")
	if id, ok := actorID.(int64); ok && id == targetID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "admins cannot delete themselves"})
		return
	}

	res, err := h.DB.Exec(`DELETE FROM users WHERE id = $1`, targetID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "delete failed"})
		return
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type adminBoardRow struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	UserID    int64  `json:"user_id"`
	UserEmail string `json:"user_email"`
	CreatedAt string `json:"created_at"`
}

// ListBoards returns every board in the system with its owner email.
func (h *AdminHandler) ListBoards(c *gin.Context) {
	rows, err := h.DB.Query(
		`SELECT b.id, b.name, b.user_id, u.email, b.created_at
		   FROM boards b
		   JOIN users u ON u.id = b.user_id
		  ORDER BY b.id ASC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lookup failed"})
		return
	}
	defer rows.Close()

	boards := []adminBoardRow{}
	for rows.Next() {
		var b adminBoardRow
		if err := rows.Scan(&b.ID, &b.Name, &b.UserID, &b.UserEmail, &b.CreatedAt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "scan failed"})
			return
		}
		boards = append(boards, b)
	}
	c.JSON(http.StatusOK, gin.H{"boards": boards})
}
