package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
)

type ChecklistHandler struct {
	DB *sql.DB
}

type createChecklistReq struct {
	Text     string   `json:"text"`
	Position *float64 `json:"position"`
}

func (h *ChecklistHandler) Create(c *gin.Context) {
	cardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in createChecklistReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "text is required"})
		return
	}
	if in.Position == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "position is required"})
		return
	}
	item, err := db.CreateChecklistItem(h.DB, userID(c), cardID, in.Text, *in.Position)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

type updateChecklistReq struct {
	Text     *string  `json:"text"`
	Done     *int     `json:"done"`
	Position *float64 `json:"position"`
}

func (h *ChecklistHandler) Update(c *gin.Context) {
	itemID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in updateChecklistReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if in.Text == nil && in.Done == nil && in.Position == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one field must be provided"})
		return
	}
	if in.Text != nil {
		trimmed := strings.TrimSpace(*in.Text)
		if trimmed == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "text cannot be empty"})
			return
		}
		in.Text = &trimmed
	}
	if in.Done != nil {
		// Wire format: done is integer 0/1 (spec §6). Reject anything else.
		if *in.Done != 0 && *in.Done != 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "done must be 0 or 1"})
			return
		}
	}
	item, err := db.UpdateChecklistItem(h.DB, userID(c), itemID, db.ChecklistItemPatch{
		Text:     in.Text,
		Done:     in.Done,
		Position: in.Position,
	})
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *ChecklistHandler) Delete(c *gin.Context) {
	itemID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	if err := db.DeleteChecklistItem(h.DB, userID(c), itemID); err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
