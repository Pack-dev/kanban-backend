package handlers

import (
	"net/http"
	"testing"
)

// labelResp mirrors the bare-label shape returned by POST/PUT.
type labelResp struct {
	ID        int64  `json:"id"`
	BoardID   int64  `json:"board_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	CreatedAt string `json:"created_at"`
}

// createLabel POSTs a label and returns the decoded response. Fails the test
// on non-201 (so it composes with the happy-path helpers).
func createLabel(t *testing.T, r http.Handler, token string, boardID int64, name, color string) labelResp {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/boards/"+itoa(boardID)+"/labels", token, map[string]any{
		"name":  name,
		"color": color,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create label %q: status=%d body=%s", name, w.Code, w.Body.String())
	}
	var lbl labelResp
	decodeJSON(t, w, &lbl)
	return lbl
}

func TestLabels_RequireAuth(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	for _, c := range []struct {
		method, path string
	}{
		{http.MethodPost, "/api/boards/1/labels"},
		{http.MethodPut, "/api/labels/1"},
		{http.MethodDelete, "/api/labels/1"},
		{http.MethodPost, "/api/cards/1/labels"},
		{http.MethodDelete, "/api/cards/1/labels/1"},
	} {
		w := doJSON(t, r, c.method, c.path, "", map[string]any{"name": "x", "color": "label-1"})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: expected 401 got %d", c.method, c.path, w.Code)
		}
	}
}

func TestLabels_Create_HappyPath(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")

	lbl := createLabel(t, r, token, b.ID, "urgent", "label-1")
	if lbl.BoardID != b.ID {
		t.Fatalf("board_id mismatch: got %d want %d", lbl.BoardID, b.ID)
	}
	if lbl.Name != "urgent" || lbl.Color != "label-1" {
		t.Fatalf("unexpected label: %+v", lbl)
	}
	if lbl.ID == 0 || lbl.CreatedAt == "" {
		t.Fatalf("missing id/created_at: %+v", lbl)
	}
}

func TestLabels_Create_RejectsInvalidColor(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	path := "/api/boards/" + itoa(b.ID) + "/labels"

	for _, bad := range []string{"red", "label-0", "label-9", "label-1 ", "", "Label-1"} {
		w := doJSON(t, r, http.MethodPost, path, token, map[string]any{
			"name":  "x",
			"color": bad,
		})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("color=%q: expected 400 got %d body=%s", bad, w.Code, w.Body.String())
		}
	}
}

func TestLabels_Create_RequiresFields(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	path := "/api/boards/" + itoa(b.ID) + "/labels"

	cases := []map[string]any{
		{"color": "label-1"},                  // missing name
		{"name": "x"},                         // missing color
		{"name": "", "color": "label-1"},      // empty name
		{"name": "   ", "color": "label-1"},   // whitespace name
	}
	for _, body := range cases {
		w := doJSON(t, r, http.MethodPost, path, token, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %v, got %d body=%s", body, w.Code, w.Body.String())
		}
	}
}

func TestLabels_Create_RejectsForeignBoard(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	b := createBoard(t, r, alice, "Alpha")

	w := doJSON(t, r, http.MethodPost, "/api/boards/"+itoa(b.ID)+"/labels", mallory, map[string]any{
		"name":  "sneaky",
		"color": "label-1",
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestLabels_Update_PatchesAndValidates(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	lbl := createLabel(t, r, token, b.ID, "urgent", "label-1")
	path := "/api/labels/" + itoa(lbl.ID)

	// rename
	w := doJSON(t, r, http.MethodPut, path, token, map[string]any{"name": "blocker"})
	if w.Code != http.StatusOK {
		t.Fatalf("rename: %d body=%s", w.Code, w.Body.String())
	}
	var got labelResp
	decodeJSON(t, w, &got)
	if got.Name != "blocker" || got.Color != "label-1" {
		t.Fatalf("rename produced %+v", got)
	}

	// recolor
	w = doJSON(t, r, http.MethodPut, path, token, map[string]any{"color": "label-7"})
	if w.Code != http.StatusOK {
		t.Fatalf("recolor: %d", w.Code)
	}
	decodeJSON(t, w, &got)
	if got.Color != "label-7" {
		t.Fatalf("color not updated: %+v", got)
	}

	// invalid color
	w = doJSON(t, r, http.MethodPut, path, token, map[string]any{"color": "purple"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad color: expected 400 got %d", w.Code)
	}

	// empty body
	w = doJSON(t, r, http.MethodPut, path, token, map[string]any{})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty body: expected 400 got %d", w.Code)
	}

	// blank name
	w = doJSON(t, r, http.MethodPut, path, token, map[string]any{"name": "   "})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("blank name: expected 400 got %d", w.Code)
	}
}

func TestLabels_CrossUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	b := createBoard(t, r, alice, "Alpha")
	lbl := createLabel(t, r, alice, b.ID, "urgent", "label-1")

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/labels/" + itoa(lbl.ID), map[string]any{"name": "evil"}},
		{http.MethodDelete, "/api/labels/" + itoa(lbl.ID), nil},
	} {
		w := doJSON(t, r, c.method, c.path, mallory, c.body)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s %s: expected 404 got %d body=%s", c.method, c.path, w.Code, w.Body.String())
		}
	}
}

func TestLabels_Delete(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	lbl := createLabel(t, r, token, b.ID, "urgent", "label-1")

	w := doJSON(t, r, http.MethodDelete, "/api/labels/"+itoa(lbl.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete: %d body=%s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodDelete, "/api/labels/"+itoa(lbl.ID), token, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("re-delete: expected 404 got %d", w.Code)
	}
}

// --- attach / detach ---

func TestLabels_AttachDetach_HappyPath(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	lbl := createLabel(t, r, token, b.ID, "urgent", "label-1")

	// attach
	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(card.ID)+"/labels", token, map[string]any{
		"label_id": lbl.ID,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("attach: %d body=%s", w.Code, w.Body.String())
	}

	// hydrated view should now show the label on the card
	w = doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated: %d body=%s", w.Code, w.Body.String())
	}
	// quick structural check using the existing test types
	type hCard struct {
		ID     int64       `json:"id"`
		Labels []labelResp `json:"labels"`
	}
	type hCol struct {
		Cards []hCard `json:"cards"`
	}
	var hyd struct {
		Columns []hCol      `json:"columns"`
		Labels  []labelResp `json:"labels"`
	}
	decodeJSON(t, w, &hyd)
	if len(hyd.Labels) != 1 || hyd.Labels[0].ID != lbl.ID {
		t.Fatalf("board-level labels missing: %+v", hyd.Labels)
	}
	if len(hyd.Columns[0].Cards[0].Labels) != 1 || hyd.Columns[0].Cards[0].Labels[0].ID != lbl.ID {
		t.Fatalf("per-card labels missing: %+v", hyd.Columns[0].Cards[0].Labels)
	}

	// detach
	w = doJSON(t, r, http.MethodDelete, "/api/cards/"+itoa(card.ID)+"/labels/"+itoa(lbl.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("detach: %d body=%s", w.Code, w.Body.String())
	}

	// re-detach is 404
	w = doJSON(t, r, http.MethodDelete, "/api/cards/"+itoa(card.ID)+"/labels/"+itoa(lbl.ID), token, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("re-detach: expected 404 got %d", w.Code)
	}
}

func TestLabels_Attach_RequiresLabelID(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)

	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(card.ID)+"/labels", token, map[string]any{})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing label_id: expected 400 got %d body=%s", w.Code, w.Body.String())
	}
}

// Idempotency: re-attaching the same label is a 200 ok no-op.
// Rationale documented in db/labels.go on AttachLabel.
func TestLabels_Attach_IsIdempotent(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	lbl := createLabel(t, r, token, b.ID, "urgent", "label-1")
	path := "/api/cards/" + itoa(card.ID) + "/labels"

	for i := 0; i < 2; i++ {
		w := doJSON(t, r, http.MethodPost, path, token, map[string]any{"label_id": lbl.ID})
		if w.Code != http.StatusOK {
			t.Fatalf("attach #%d: expected 200 got %d body=%s", i, w.Code, w.Body.String())
		}
	}

	// And the card still has exactly one label, not two.
	w := doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated: %d", w.Code)
	}
	type hCard struct {
		Labels []labelResp `json:"labels"`
	}
	type hCol struct {
		Cards []hCard `json:"cards"`
	}
	var hyd struct {
		Columns []hCol `json:"columns"`
	}
	decodeJSON(t, w, &hyd)
	if got := len(hyd.Columns[0].Cards[0].Labels); got != 1 {
		t.Fatalf("idempotent attach should leave 1 label, got %d", got)
	}
}

// THE load-bearing isolation test: same user, two boards, each with its own
// label. Attaching board2's label to a card in board1 must 404 (spec §6).
func TestLabels_Attach_CrossBoardSameUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")

	b1 := createBoard(t, r, token, "B1")
	b2 := createBoard(t, r, token, "B2")
	col1 := createColumn(t, r, token, b1.ID, "Todo", 1.0)
	card1 := createCard(t, r, token, col1.ID, "Buy milk", 1.0)
	lbl2 := createLabel(t, r, token, b2.ID, "urgent-on-b2", "label-1")

	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(card1.ID)+"/labels", token, map[string]any{
		"label_id": lbl2.ID,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-board attach: expected 404 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestLabels_Attach_CrossUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")

	bA := createBoard(t, r, alice, "A")
	colA := createColumn(t, r, alice, bA.ID, "Todo", 1.0)
	cardA := createCard(t, r, alice, colA.ID, "Buy milk", 1.0)
	lblA := createLabel(t, r, alice, bA.ID, "urgent", "label-1")

	bM := createBoard(t, r, mallory, "M")
	colM := createColumn(t, r, mallory, bM.ID, "Todo", 1.0)
	cardM := createCard(t, r, mallory, colM.ID, "Spy", 1.0)

	// Mallory tries to attach Alice's label to her own card.
	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(cardM.ID)+"/labels", mallory, map[string]any{
		"label_id": lblA.ID,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("attach foreign label: expected 404 got %d", w.Code)
	}

	// Mallory tries to attach her own (yet-to-be-created) label to Alice's card.
	lblM := createLabel(t, r, mallory, bM.ID, "spy", "label-2")
	w = doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(cardA.ID)+"/labels", mallory, map[string]any{
		"label_id": lblM.ID,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("attach to foreign card: expected 404 got %d", w.Code)
	}
}

// Cascade: deleting a label clears card_labels rows so the card no longer
// shows it in the hydrated view.
func TestLabels_Delete_CascadesCardLabels(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	card := createCard(t, r, token, col.ID, "Buy milk", 1.0)
	lbl := createLabel(t, r, token, b.ID, "urgent", "label-1")

	w := doJSON(t, r, http.MethodPost, "/api/cards/"+itoa(card.ID)+"/labels", token, map[string]any{
		"label_id": lbl.ID,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("attach: %d", w.Code)
	}

	w = doJSON(t, r, http.MethodDelete, "/api/labels/"+itoa(lbl.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete label: %d", w.Code)
	}

	w = doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated: %d", w.Code)
	}
	type hCard struct {
		Labels []labelResp `json:"labels"`
	}
	type hCol struct {
		Cards []hCard `json:"cards"`
	}
	var hyd struct {
		Columns []hCol      `json:"columns"`
		Labels  []labelResp `json:"labels"`
	}
	decodeJSON(t, w, &hyd)
	if len(hyd.Labels) != 0 {
		t.Fatalf("board labels should be empty after delete, got %+v", hyd.Labels)
	}
	if got := len(hyd.Columns[0].Cards[0].Labels); got != 0 {
		t.Fatalf("card labels should be empty after delete, got %d", got)
	}
}
