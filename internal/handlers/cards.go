package handlers

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/models"
)

type CardsHandler struct {
	DB *sql.DB
}

type createCardReq struct {
	Title    string   `json:"title"`
	Position *float64 `json:"position"`
}

// cardResponse wraps a Card with the always-present labels/checklist arrays
// the frontend depends on (empty in M2; populated by future label/checklist
// endpoints in M4).
type cardResponse struct {
	models.Card
	Labels    []models.Label         `json:"labels"`
	Checklist []models.ChecklistItem `json:"checklist"`
}

func wrapCard(card *models.Card) cardResponse {
	return cardResponse{
		Card:      *card,
		Labels:    []models.Label{},
		Checklist: []models.ChecklistItem{},
	}
}

func (h *CardsHandler) Create(c *gin.Context) {
	columnID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	var in createCardReq
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required"})
		return
	}
	if in.Position == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "position is required"})
		return
	}
	card, err := db.CreateCard(h.DB, userID(c), columnID, in.Title, *in.Position)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, wrapCard(card))
}

// rawUpdateCardReq is decoded with a json.Decoder so we can distinguish
// "due_date absent" from "due_date present and null". A plain struct can't
// tell those apart with a single *string pointer.
type rawUpdateCardReq struct {
	Title       *string         `json:"title"`
	Description *string         `json:"description"`
	DueDate     json.RawMessage `json:"due_date"`
	Position    *float64        `json:"position"`
	ColumnID    *int64          `json:"column_id"`
}

// dateLayout is the only accepted on-the-wire date format (spec §6).
const dateLayout = "2006-01-02"

func (h *CardsHandler) Update(c *gin.Context) {
	cardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" || trimmed == "{}" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one field must be provided"})
		return
	}

	// Parse as a map first so we can detect "due_date":null vs missing key.
	// Using a permissive decoder keeps the surface tolerant; rejecting truly
	// malformed JSON still happens via the second decode pass.
	var asMap map[string]json.RawMessage
	if err := json.Unmarshal(body, &asMap); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if len(asMap) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one field must be provided"})
		return
	}

	var in rawUpdateCardReq
	if err := json.Unmarshal(body, &in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}

	patch := db.CardPatch{
		Title:       in.Title,
		Description: in.Description,
		Position:    in.Position,
		ColumnID:    in.ColumnID,
	}

	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "title cannot be empty"})
			return
		}
		patch.Title = &t
	}

	if _, present := asMap["due_date"]; present {
		patch.HasDueDate = true
		// JSON null arrives as a 4-byte raw of "null"; an absent key is the
		// nil RawMessage handled above.
		if len(in.DueDate) == 0 || string(in.DueDate) == "null" {
			patch.DueDate = nil
		} else {
			var s string
			if err := json.Unmarshal(in.DueDate, &s); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "due_date must be a YYYY-MM-DD string or null"})
				return
			}
			if _, err := time.Parse(dateLayout, s); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "due_date must be in YYYY-MM-DD format"})
				return
			}
			patch.DueDate = &s
		}
	}

	if patch.Title == nil && patch.Description == nil && !patch.HasDueDate &&
		patch.Position == nil && patch.ColumnID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one field must be provided"})
		return
	}

	card, err := db.UpdateCard(h.DB, userID(c), cardID, patch)
	if err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, wrapCard(card))
}

func (h *CardsHandler) Delete(c *gin.Context) {
	cardID, ok := parseInt64Param(c, "id")
	if !ok {
		return
	}
	if err := db.DeleteCard(h.DB, userID(c), cardID); err != nil {
		respondDBErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
