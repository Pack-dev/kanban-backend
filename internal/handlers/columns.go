package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
)

type ColumnsHandler struct {
	DB *sql.DB
}

type createColumnReq struct {
	Name     string   `json:"name"`
	Position *float64 `json:"position"`
}

func (h *ColumnsHandler) Create(c *gin.Context) {
	boardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in createColumnReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	if in.Position == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "position is required"})
		return
	}
	col, err := db.CreateColumn(h.DB, userID(c), boardID, in.Name, *in.Position)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, col)
}

type updateColumnReq struct {
	Name     *string  `json:"name"`
	Position *float64 `json:"position"`
}

func (h *ColumnsHandler) Update(c *gin.Context) {
	columnID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in updateColumnReq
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
	col, err := db.UpdateColumn(h.DB, userID(c), columnID, in.Name, in.Position)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, col)
}

func (h *ColumnsHandler) Delete(c *gin.Context) {
	columnID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	if err := db.DeleteColumn(h.DB, userID(c), columnID); err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
