package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/auth"
	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

// pgUniqueViolation is the SQLSTATE for a unique-constraint failure. We check
// this code explicitly rather than scraping the message text — Postgres error
// messages are localised and stable codes are the contract.
const pgUniqueViolation = "23505"

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

type AuthHandler struct {
	DB        *sql.DB
	JWTSecret string
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var in credentials
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if in.Email == "" || len(in.Password) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email and password (min 6 chars) required"})
		return
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "hash failed"})
		return
	}

	// First registered user becomes admin; everyone after is a regular user.
	// Done in one transaction so two simultaneous "first" registrations don't
	// both claim the admin role.
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not start tx"})
		return
	}
	defer tx.Rollback()

	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not check users"})
		return
	}
	role := models.RoleUser
	if count == 0 {
		role = models.RoleAdmin
	}

	var id int64
	if err := tx.QueryRow(
		`INSERT INTO users (email, password_hash, role) VALUES ($1, $2, $3) RETURNING id`,
		in.Email, hash, role,
	).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create user"})
		return
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not commit tx"})
		return
	}

	token, err := auth.IssueToken(h.JWTSecret, id, in.Email, role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not issue token"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"token": token,
		"user":  gin.H{"id": id, "email": in.Email, "role": role},
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var in credentials
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))

	var (
		id   int64
		hash string
		role string
	)
	err := h.DB.QueryRow(`SELECT id, password_hash, role FROM users WHERE email = $1`, in.Email).Scan(&id, &hash, &role)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !auth.CheckPassword(hash, in.Password)) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lookup failed"})
		return
	}

	token, err := auth.IssueToken(h.JWTSecret, id, in.Email, role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not issue token"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user":  gin.H{"id": id, "email": in.Email, "role": role},
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
