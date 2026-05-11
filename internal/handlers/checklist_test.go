package handlers

import (
	"encoding/json"
	"net/http"
	"testing"
)

// checklistResp mirrors the bare-item shape — note `done` is integer 0/1.
type checklistResp struct {
	ID        int64   `json:"id"`
	CardID    int64   `json:"card_id"`
	Text      string  `json:"text"`
	Done      int     `json:"done"`
	Position  float64 `json:"position"`
	CreatedAt string  `json:"created_at"`
}

func createChecklistItem(t *testing.T, r http.Handler, token string, cardID int64, text string, pos float64) checklistResp {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(cardID)+"/checklist", token, map[string]any{
		"text":     text,
		"position": pos,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create checklist %q: status=%d body=%s", text, w.Code, w.Body.String())
	}
	var it checklistResp
	decodeJSON(t, w, &it)
	return it
}

func TestChecklist_RequireAuth(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	for _, c := range []struct {
		method, path string
	}{
		{http.MethodPost, "/api/cards/1/checklist"},
		{http.MethodPut, "/api/checklist/1"},
		{http.MethodDelete, "/api/checklist/1"},
	} {
		w := doJSON(t, r, c.method, c.path, "", map[string]any{"text": "x", "position": 1.0})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: expected 401 got %d", c.method, c.path, w.Code)
		}
	}
}

func TestChecklist_Create_HappyPath(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(card.ID)+"/checklist", token, map[string]any{
		"text":     "step 1",
		"position": 1.0,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d body=%s", w.Code, w.Body.String())
	}

	// Decode as raw to assert `done` is an integer JSON value, not a bool.
	// Snapshot the bytes so we can re-decode in two shapes.
	bodyBytes := w.Body.Bytes()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(bodyBytes, &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	if string(raw["done"]) != "0" {
		t.Fatalf("expected done=0 (integer), got %q", string(raw["done"]))
	}

	var got checklistResp
	if err := json.Unmarshal(bodyBytes, &got); err != nil {
		t.Fatalf("decode typed: %v", err)
	}
	if got.CardID != card.ID || got.Text != "step 1" || got.Position != 1.0 || got.Done != 0 {
		t.Fatalf("unexpected item: %+v", got)
	}
}

func TestChecklist_Create_RequiresFields(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	path := "/api/cards/" + itoa(card.ID) + "/checklist"

	cases := []map[string]any{
		{"text": "x"},                    // missing position
		{"position": 1.0},                // missing text
		{"text": "", "position": 1.0},    // empty text
		{"text": "   ", "position": 1.0}, // whitespace text
	}
	for _, body := range cases {
		w := doJSON(t, r, http.MethodPost, path, token, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %v got %d body=%s", body, w.Code, w.Body.String())
		}
	}
}

func TestChecklist_Create_RejectsForeignCard(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	bA := createBoard(t, r, alice, "Alpha")
	colA := createColumn(t, r, alice, bA.ID, "Todo", 1.0)
	cardA := createCard(t, r, alice, colA.ID, "Buy milk", 1.0)

	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(cardA.ID)+"/checklist", mallory, map[string]any{
		"text": "spy", "position": 1.0,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestChecklist_Update_PatchesAndDoneIsInt(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	it := createChecklistItem(t, r, token, card.ID, "step 1", 1.0)
	path := "/api/checklist/" + itoa(it.ID)

	// text
	w := doJSON(t, r, http.MethodPut, path, token, map[string]any{"text": "step one"})
	if w.Code != http.StatusOK {
		t.Fatalf("text: %d body=%s", w.Code, w.Body.String())
	}
	var got checklistResp
	decodeJSON(t, w, &got)
	if got.Text != "step one" {
		t.Fatalf("text not updated: %+v", got)
	}

	// done -> 1
	w = doJSON(t, r, http.MethodPut, path, token, map[string]any{"done": 1})
	if w.Code != http.StatusOK {
		t.Fatalf("done=1: %d", w.Code)
	}
	var raw map[string]json.RawMessage
	decodeJSON(t, w, &raw)
	if string(raw["done"]) != "1" {
		t.Fatalf("done should serialize as integer 1, got %q", string(raw["done"]))
	}

	// done -> 0
	w = doJSON(t, r, http.MethodPut, path, token, map[string]any{"done": 0})
	if w.Code != http.StatusOK {
		t.Fatalf("done=0: %d", w.Code)
	}
	decodeJSON(t, w, &raw)
	if string(raw["done"]) != "0" {
		t.Fatalf("done should serialize as integer 0, got %q", string(raw["done"]))
	}

	// position
	w = doJSON(t, r, http.MethodPut, path, token, map[string]any{"position": 5.25})
	if w.Code != http.StatusOK {
		t.Fatalf("position: %d", w.Code)
	}
	decodeJSON(t, w, &got)
	if got.Position != 5.25 {
		t.Fatalf("position not updated: %+v", got)
	}
}

func TestChecklist_Update_RejectsBadDone(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	it := createChecklistItem(t, r, token, card.ID, "step 1", 1.0)
	path := "/api/checklist/" + itoa(it.ID)

	for _, bad := range []any{2, -1, 99} {
		w := doJSON(t, r, http.MethodPut, path, token, map[string]any{"done": bad})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("done=%v: expected 400 got %d body=%s", bad, w.Code, w.Body.String())
		}
	}

	// `done: true` (bool, not int) is rejected at JSON-decode time.
	w := doRaw(t, r, http.MethodPut, path, token, `{"done":true}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("done=true: expected 400 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestChecklist_Update_EmptyBodyIs400(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	it := createChecklistItem(t, r, token, card.ID, "step 1", 1.0)

	w := doJSON(t, r, http.MethodPut, "/api/checklist/"+itoa(it.ID), token, map[string]any{})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty body: expected 400 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestChecklist_CrossUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	b := createBoard(t, r, alice, "Alpha")
	col := createColumn(t, r, alice, b.ID, "Todo", 1.0)
	card := createCard(t, r, alice, col.ID, "Buy milk", 1.0)
	it := createChecklistItem(t, r, alice, card.ID, "step 1", 1.0)

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/checklist/" + itoa(it.ID), map[string]any{"text": "evil"}},
		{http.MethodDelete, "/api/checklist/" + itoa(it.ID), nil},
	} {
		w := doJSON(t, r, c.method, c.path, mallory, c.body)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s %s: expected 404 got %d body=%s", c.method, c.path, w.Code, w.Body.String())
		}
	}
}

func TestChecklist_Delete(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	it := createChecklistItem(t, r, token, card.ID, "step 1", 1.0)

	w := doJSON(t, r, http.MethodDelete, "/api/checklist/"+itoa(it.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete: %d body=%s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodDelete, "/api/checklist/"+itoa(it.ID), token, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("re-delete: expected 404 got %d", w.Code)
	}
}

// Cascade: deleting the parent card removes its checklist items so the
// hydrated view returns no orphans. We verify by deleting the card and
// confirming a fresh checklist item id (re-issued by SQLite is possible but
// what matters is the previously-known id is gone from the hydrated tree —
// and any future query on it returns 404).
func TestChecklist_CardDelete_CascadesItems(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	it1 := createChecklistItem(t, r, token, card.ID, "step 1", 1.0)
	it2 := createChecklistItem(t, r, token, card.ID, "step 2", 2.0)

	// Delete the parent card.
	w := doJSON(t, r, http.MethodDelete, "/api/cards/"+itoa(card.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete card: %d", w.Code)
	}

	// Both items should now 404 on PUT.
	for _, id := range []int64{it1.ID, it2.ID} {
		w = doJSON(t, r, http.MethodPut, "/api/checklist/"+itoa(id), token, map[string]any{"done": 1})
		if w.Code != http.StatusNotFound {
			t.Fatalf("checklist item %d should be gone, got %d body=%s", id, w.Code, w.Body.String())
		}
	}
}

// Reorder + done-toggle integration: add 3 items, mark one done, reorder, and
// confirm the hydrated view returns them in the expected order with the right
// `done` integers.
func TestChecklist_ReorderAndToggle(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	it1 := createChecklistItem(t, r, token, card.ID, "a", 1.0)
	it2 := createChecklistItem(t, r, token, card.ID, "b", 2.0)
	_ = createChecklistItem(t, r, token, card.ID, "c", 3.0)

	// Toggle it2.done = 1
	w := doJSON(t, r, http.MethodPut, "/api/checklist/"+itoa(it2.ID), token, map[string]any{"done": 1})
	if w.Code != http.StatusOK {
		t.Fatalf("toggle: %d", w.Code)
	}

	// Move it1 to the end (position 4.0). New order: b, c, a.
	w = doJSON(t, r, http.MethodPut, "/api/checklist/"+itoa(it1.ID), token, map[string]any{"position": 4.0})
	if w.Code != http.StatusOK {
		t.Fatalf("reorder: %d", w.Code)
	}

	// Hydrated view — order by position, integer dones.
	w = doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated: %d", w.Code)
	}
	type hCard struct {
		Checklist []checklistResp `json:"checklist"`
	}
	type hCol struct {
		Cards []hCard `json:"cards"`
	}
	var hyd struct {
		Columns []hCol `json:"columns"`
	}
	decodeJSON(t, w, &hyd)

	items := hyd.Columns[0].Cards[0].Checklist
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	wantTexts := []string{"b", "c", "a"}
	for i, want := range wantTexts {
		if items[i].Text != want {
			t.Fatalf("order[%d]: want %q got %q (full: %+v)", i, want, items[i].Text, items)
		}
	}
	// `b` is the one we marked done.
	if items[0].Done != 1 {
		t.Fatalf("item[0] (b) should be done=1, got %d", items[0].Done)
	}
	if items[1].Done != 0 || items[2].Done != 0 {
		t.Fatalf("other items should be done=0, got %+v", items)
	}
}
