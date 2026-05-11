package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
)

type LabelsHandler struct {
	DB *sql.DB
}

// respondLabelErr maps the label-specific error envelope. ErrInvalidColor → 400
// with a precise message; everything else falls through to respondDBErr.
func respondLabelErr(c *gin.Context, err error) {
	if errors.Is(err, db.ErrInvalidColor) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "color must be one of label-1..label-8"})
		return
	}
	respondDBErr(c, err)
}

type createLabelReq struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

func (h *LabelsHandler) Create(c *gin.Context) {
	boardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in createLabelReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	if in.Color == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "color is required"})
		return
	}
	// Validate color *before* the board-ownership lookup so a foreign user
	// poking at this endpoint still gets 404 (not 400) — but a valid-color
	// request must surface a 400 even if the board exists. The DB layer
	// already enforces this ordering: CreateLabel checks color first.
	lbl, err := db.CreateLabel(h.DB, userID(c), boardID, in.Name, in.Color)
	if err != nil {
		respondLabelErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, lbl)
}

type updateLabelReq struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

func (h *LabelsHandler) Update(c *gin.Context) {
	labelID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in updateLabelReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if in.Name == nil && in.Color == nil {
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
	lbl, err := db.UpdateLabel(h.DB, userID(c), labelID, in.Name, in.Color)
	if err != nil {
		respondLabelErr(c, err)
		return
	}
	c.JSON(http.StatusOK, lbl)
}

func (h *LabelsHandler) Delete(c *gin.Context) {
	labelID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	if err := db.DeleteLabel(h.DB, userID(c), labelID); err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- card_labels (attach / detach) ---

type attachLabelReq struct {
	LabelID *int64 `json:"label_id"`
}

func (h *LabelsHandler) Attach(c *gin.Context) {
	cardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in attachLabelReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if in.LabelID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "label_id is required"})
		return
	}
	if err := db.AttachLabel(h.DB, userID(c), cardID, *in.LabelID); err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *LabelsHandler) Detach(c *gin.Context) {
	cardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	labelID, ok := parseInt64Param(c, "labelId")
	if !ok {
		return
	}
	if err := db.DetachLabel(h.DB, userID(c), cardID, labelID); err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
