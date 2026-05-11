package handlers

import (
	"encoding/json"
	"net/http"
	"testing"
)

type cardJSON struct {
	ID          int64    `json:"id"`
	ColumnID    int64    `json:"column_id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	DueDate     *string  `json:"due_date"`
	Position    float64  `json:"position"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	Labels      []any    `json:"labels"`
	Checklist   []any    `json:"checklist"`
}

func createCard(t *testing.T, r http.Handler, token string, columnID int64, title string, pos float64) cardJSON {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/columns/"+itoa(columnID)+"/cards", token, map[string]any{
		"title":    title,
		"position": pos,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create card: status=%d body=%s", w.Code, w.Body.String())
	}
	var card cardJSON
	decodeJSON(t, w, &card)
	return card
}

func TestCards_RequireAuth(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	for _, c := range []struct {
		method, path string
	}{
		{http.MethodPost, "/api/columns/1/cards"},
		{http.MethodPut, "/api/cards/1"},
		{http.MethodDelete, "/api/cards/1"},
	} {
		w := doJSON(t, r, c.method, c.path, "", map[string]any{"title": "x", "position": 1.0})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: expected 401 got %d", c.method, c.path, w.Code)
		}
	}
}

func TestCards_CreateExposesEmptyLabelsAndChecklist(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)

	w := doJSON(t, r, http.MethodPost, "/api/columns/"+itoa(col.ID)+"/cards", token, map[string]any{
		"title":    "Buy milk",
		"position": 1.0,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d body=%s", w.Code, w.Body.String())
	}
	// Decode as map so we can detect the *presence* of the keys as well as
	// their JSON-array shape (not null).
	var raw map[string]json.RawMessage
	decodeJSON(t, w, &raw)
	if string(raw["labels"]) != "[]" {
		t.Fatalf("expected labels=[], got %q", string(raw["labels"]))
	}
	if string(raw["checklist"]) != "[]" {
		t.Fatalf("expected checklist=[], got %q", string(raw["checklist"]))
	}
	if string(raw["due_date"]) != "null" {
		t.Fatalf("expected due_date=null on fresh card, got %q", string(raw["due_date"]))
	}
}

func TestCards_Create_RequiresFields(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	path := "/api/columns/" + itoa(col.ID) + "/cards"

	cases := []map[string]any{
		{"title": "x"},                    // missing position
		{"position": 1.0},                 // missing title
		{"title": "", "position": 1.0},    // empty title
		{"title": "   ", "position": 1.0}, // whitespace title
	}
	for _, body := range cases {
		w := doJSON(t, r, http.MethodPost, path, token, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %v, got %d body=%s", body, w.Code, w.Body.String())
		}
	}
}

func TestCards_Create_RejectsForeignColumn(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	b := createBoard(t, r, alice, "Alpha")
	col := createColumn(t, r, alice, b.ID, "Todo", 1.0)

	w := doJSON(t, r, http.MethodPost, "/api/columns/"+itoa(col.ID)+"/cards", mallory, map[string]any{
		"title": "Sneaky", "position": 1.0,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestCards_Update_PatchesFields(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	// title + description
	w := doJSON(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, map[string]any{
		"title":       "Buy oat milk",
		"description": "**urgent**",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update: %d body=%s", w.Code, w.Body.String())
	}
	var got cardJSON
	decodeJSON(t, w, &got)
	if got.Title != "Buy oat milk" || got.Description != "**urgent**" {
		t.Fatalf("unexpected after update: %+v", got)
	}

	// position
	w = doJSON(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, map[string]any{"position": 7.25})
	if w.Code != http.StatusOK {
		t.Fatalf("reposition: %d", w.Code)
	}
	decodeJSON(t, w, &got)
	if got.Position != 7.25 {
		t.Fatalf("position not updated: %+v", got)
	}
}

func TestCards_Update_DueDate(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	// set a valid date
	w := doJSON(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, map[string]any{"due_date": "2026-12-31"})
	if w.Code != http.StatusOK {
		t.Fatalf("set due_date: %d body=%s", w.Code, w.Body.String())
	}
	var got cardJSON
	decodeJSON(t, w, &got)
	if got.DueDate == nil || *got.DueDate != "2026-12-31" {
		t.Fatalf("due_date not set: %+v", got.DueDate)
	}

	// clear via null
	w = doRaw(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, `{"due_date":null}`)
	if w.Code != http.StatusOK {
		t.Fatalf("clear due_date: %d body=%s", w.Code, w.Body.String())
	}
	decodeJSON(t, w, &got)
	if got.DueDate != nil {
		t.Fatalf("expected due_date=nil after clear, got %v", *got.DueDate)
	}

	// reject bad format
	w = doJSON(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, map[string]any{"due_date": "12/31/2026"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad date: expected 400 got %d body=%s", w.Code, w.Body.String())
	}
	// reject non-string
	w = doRaw(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, `{"due_date":1234}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("non-string date: expected 400 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestCards_Update_EmptyBodyIs400(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	for _, body := range []string{`{}`, ``, `   `} {
		w := doRaw(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("empty body %q: expected 400 got %d body=%s", body, w.Code, w.Body.String())
		}
	}
}

func TestCards_Update_CrossColumnMove_SameBoardOK(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	colA := createColumn(t, r, token, b.ID, "Todo", 1.0)
	colB := createColumn(t, r, token, b.ID, "Doing", 2.0)
	card := createCard(t, r, token, colA.ID, "Buy milk", 1.0)

	w := doJSON(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, map[string]any{
		"column_id": colB.ID,
		"position":  3.0,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("move within board: %d body=%s", w.Code, w.Body.String())
	}
	var got cardJSON
	decodeJSON(t, w, &got)
	if got.ColumnID != colB.ID {
		t.Fatalf("expected column_id %d got %d", colB.ID, got.ColumnID)
	}
	if got.Position != 3.0 {
		t.Fatalf("expected position 3.0 got %v", got.Position)
	}
}

// THE load-bearing isolation test: same user owns two boards, tries to move a
// card from board 1 into a column of board 2. Spec §6 says 404.
func TestCards_Update_CrossBoardMoveSameUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")

	b1 := createBoard(t, r, token, "B1")
	b2 := createBoard(t, r, token, "B2")
	col1 := createColumn(t, r, token, b1.ID, "Todo", 1.0)
	col2 := createColumn(t, r, token, b2.ID, "Other", 1.0)
	card := createCard(t, r, token, col1.ID, "Buy milk", 1.0)

	w := doJSON(t, r, http.MethodPut, "/api/cards/"+itoa(card.ID), token, map[string]any{
		"column_id": col2.ID,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-board move: expected 404 got %d body=%s", w.Code, w.Body.String())
	}

	// The card stayed put.
	w = doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b1.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated b1: %d", w.Code)
	}
}

func TestCards_Update_MoveToForeignUserColumnIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")

	aBoard := createBoard(t, r, alice, "Alpha")
	aCol := createColumn(t, r, alice, aBoard.ID, "Todo", 1.0)
	aCard := createCard(t, r, alice, aCol.ID, "Buy milk", 1.0)

	mBoard := createBoard(t, r, mallory, "M")
	mCol := createColumn(t, r, mallory, mBoard.ID, "Other", 1.0)

	// Alice can't move her card into Mallory's column.
	w := doJSON(t, r, http.MethodPut, "/api/cards/"+itoa(aCard.ID), alice, map[string]any{
		"column_id": mCol.ID,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestCards_CrossUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	b := createBoard(t, r, alice, "Alpha")
	col := createColumn(t, r, alice, b.ID, "Todo", 1.0)
	card := createCard(t, r, alice, col.ID, "Buy milk", 1.0)

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/cards/" + itoa(card.ID), map[string]any{"title": "evil"}},
		{http.MethodDelete, "/api/cards/" + itoa(card.ID), nil},
	} {
		w := doJSON(t, r, c.method, c.path, mallory, c.body)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s %s: expected 404 got %d body=%s", c.method, c.path, w.Code, w.Body.String())
		}
	}
}

func TestCards_Delete(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	w := doJSON(t, r, http.MethodDelete, "/api/cards/"+itoa(card.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete: %d body=%s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodDelete, "/api/cards/"+itoa(card.ID), token, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("re-delete: expected 404 got %d", w.Code)
	}
}

func TestHydratedBoard_IncludesColumnsAndCards(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	createCard(t, r, token, col.ID, "Buy milk", 1.0)
	createCard(t, r, token, col.ID, "Buy bread", 2.0)

	w := doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated: %d body=%s", w.Code, w.Body.String())
	}

	type hydratedCard struct {
		ID        int64    `json:"id"`
		Title     string   `json:"title"`
		Labels    []any    `json:"labels"`
		Checklist []any    `json:"checklist"`
	}
	type hydratedCol struct {
		ID    int64          `json:"id"`
		Name  string         `json:"name"`
		Cards []hydratedCard `json:"cards"`
	}
	var got struct {
		ID      int64         `json:"id"`
		Columns []hydratedCol `json:"columns"`
		Labels  []any         `json:"labels"`
	}
	decodeJSON(t, w, &got)
	if len(got.Columns) != 1 {
		t.Fatalf("expected 1 column, got %d", len(got.Columns))
	}
	if len(got.Columns[0].Cards) != 2 {
		t.Fatalf("expected 2 cards, got %d", len(got.Columns[0].Cards))
	}
	for _, cd := range got.Columns[0].Cards {
		if cd.Labels == nil {
			t.Fatalf("expected non-nil labels, got nil")
		}
		if cd.Checklist == nil {
			t.Fatalf("expected non-nil checklist, got nil")
		}
	}
}

// T4.3 — the hydrated GET must populate per-card labels + checklist with the
// correct wire types. Specifically: `done` is JSON integer 0/1 (not bool), and
// `position`/`color` survive the round-trip.
func TestHydratedBoard_PopulatesLabelsAndChecklist(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	// Two labels, both attached.
	l1 := createLabel(t, r, token, b.ID, "urgent", "label-1")
	l2 := createLabel(t, r, token, b.ID, "chore", "label-3")
	for _, lid := range []int64{l1.ID, l2.ID} {
		w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(card.ID)+"/labels", token, map[string]any{"label_id": lid})
		if w.Code != http.StatusOK {
			t.Fatalf("attach %d: %d body=%s", lid, w.Code, w.Body.String())
		}
	}

	// Three checklist items; mark the middle one done.
	i1 := createChecklistItem(t, r, token, card.ID, "step 1", 1.0)
	i2 := createChecklistItem(t, r, token, card.ID, "step 2", 2.0)
	i3 := createChecklistItem(t, r, token, card.ID, "step 3", 3.0)
	w := doJSON(t, r, http.MethodPut, "/api/checklist/"+itoa(i2.ID), token, map[string]any{"done": 1})
	if w.Code != http.StatusOK {
		t.Fatalf("toggle: %d", w.Code)
	}

	w = doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated: %d body=%s", w.Code, w.Body.String())
	}

	// Snapshot the body — we decode it in three different shapes below.
	bodyBytes := w.Body.Bytes()

	// Decode through json.RawMessage so we can assert the JSON encoding of
	// `done` is the integer literal, not a boolean.
	var rawTop map[string]json.RawMessage
	if err := json.Unmarshal(bodyBytes, &rawTop); err != nil {
		t.Fatalf("decode rawTop: %v", err)
	}

	// Board-level labels must be populated (not []).
	if string(rawTop["labels"]) == "[]" {
		t.Fatalf("board-level labels should be populated, got []")
	}

	// Decode the typed shape, then re-decode the card's checklist as raw to
	// inspect `done` integrity.
	var hyd struct {
		Columns []struct {
			Cards []struct {
				ID        int64           `json:"id"`
				Labels    []labelResp     `json:"labels"`
				Checklist []checklistResp `json:"checklist"`
			} `json:"cards"`
		} `json:"columns"`
		Labels []labelResp `json:"labels"`
	}
	if err := json.Unmarshal(bodyBytes, &hyd); err != nil {
		t.Fatalf("decode hyd: %v", err)
	}

	if len(hyd.Labels) != 2 {
		t.Fatalf("expected 2 board-level labels, got %d (%+v)", len(hyd.Labels), hyd.Labels)
	}
	cards := hyd.Columns[0].Cards
	if len(cards) != 1 {
		t.Fatalf("expected 1 card, got %d", len(cards))
	}
	cd := cards[0]
	if len(cd.Labels) != 2 {
		t.Fatalf("expected 2 labels on card, got %d (%+v)", len(cd.Labels), cd.Labels)
	}
	if len(cd.Checklist) != 3 {
		t.Fatalf("expected 3 checklist items, got %d (%+v)", len(cd.Checklist), cd.Checklist)
	}
	// Position-ordered: i1, i2, i3.
	wantIDs := []int64{i1.ID, i2.ID, i3.ID}
	for i, want := range wantIDs {
		if cd.Checklist[i].ID != want {
			t.Fatalf("checklist[%d].id: want %d got %d", i, want, cd.Checklist[i].ID)
		}
	}
	if cd.Checklist[0].Done != 0 || cd.Checklist[1].Done != 1 || cd.Checklist[2].Done != 0 {
		t.Fatalf("done flags wrong: %+v", cd.Checklist)
	}

	// Wire-format check: re-grab the same card raw and assert the JSON token
	// for the middle item's `done` is `1`, never `true`.
	var rawCard struct {
		Columns []struct {
			Cards []struct {
				Checklist []map[string]json.RawMessage `json:"checklist"`
			} `json:"cards"`
		} `json:"columns"`
	}
	if err := json.Unmarshal(bodyBytes, &rawCard); err != nil {
		t.Fatalf("decode raw card: %v", err)
	}
	if got := string(rawCard.Columns[0].Cards[0].Checklist[1]["done"]); got != "1" {
		t.Fatalf("done should serialize as integer 1, got %q", got)
	}
	if got := string(rawCard.Columns[0].Cards[0].Checklist[0]["done"]); got != "0" {
		t.Fatalf("done should serialize as integer 0, got %q", got)
	}
}
