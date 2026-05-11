package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/middleware"
)

type BoardsHandler struct {
	DB *sql.DB
}

// userID pulls the JWT-injected user id from the gin context. Routes using
// this helper are mounted behind middleware.RequireAuth so the value is
// always present.
func userID(c *gin.Context) int64 {
	v, _ := c.Get(middleware.ContextUserID)
	id, _ := v.(int64)
	return id
}

// parseInt64Param reads a path parameter and rejects non-numeric values with
// a 404 — never 400. This mirrors the spec rule that any unresolvable resource
// id should look exactly like "not yours". Returns (0, false) on failure and
// writes the response.
func parseInt64Param(c *gin.Context, name string) (int64, bool) {
	raw := c.Param(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return 0, false
	}
	return id, true
}

// respondDBErr maps internal db errors to status codes. ErrNotFound -> 404
// (with "not found" envelope), everything else -> 500.
func respondDBErr(c *gin.Context, err error) {
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

// --- Boards ---

func (h *BoardsHandler) List(c *gin.Context) {
	boards, err := db.ListBoards(h.DB, userID(c))
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"boards": boards})
}

type createBoardReq struct {
	Name string `json:"name"`
}

func (h *BoardsHandler) Create(c *gin.Context) {
	var in createBoardReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	b, err := db.CreateBoard(h.DB, userID(c), in.Name)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, b)
}

func (h *BoardsHandler) GetHydrated(c *gin.Context) {
	boardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	hb, err := db.GetHydratedBoard(h.DB, userID(c), boardID)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, hb)
}

// updateBoardReq uses pointers so we can tell "field absent" (nil) from "field
// present with zero value" (non-nil pointing at "" or 0). The empty-body case
// (both nil) is rejected with 400 per spec §6.
type updateBoardReq struct {
	Name     *string  `json:"name"`
	Position *float64 `json:"position"`
}

func (h *BoardsHandler) Update(c *gin.Context) {
	boardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in updateBoardReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if in.Name == nil && in.Position == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one field must be provided"})
		return
	}
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name cannot be empty"})
			return
		}
		in.Name = &trimmed
	}
	b, err := db.UpdateBoard(h.DB, userID(c), boardID, in.Name, in.Position)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, b)
}

func (h *BoardsHandler) Delete(c *gin.Context) {
	boardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	if err := db.DeleteBoard(h.DB, userID(c), boardID); err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
