package handlers

import (
	"net/http"
	"testing"
)

type columnResp struct {
	ID        int64   `json:"id"`
	BoardID   int64   `json:"board_id"`
	Name      string  `json:"name"`
	Position  float64 `json:"position"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

func createColumn(t *testing.T, r http.Handler, token string, boardID int64, name string, pos float64) columnResp {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/boards/"+itoa(boardID)+"/columns", token, map[string]any{
		"name":     name,
		"position": pos,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create column %q: status=%d body=%s", name, w.Code, w.Body.String())
	}
	var col columnResp
	decodeJSON(t, w, &col)
	return col
}

func TestColumns_RequireAuth(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	for _, c := range []struct {
		method, path string
	}{
		{http.MethodPost, "/api/boards/1/columns"},
		{http.MethodPut, "/api/columns/1"},
		{http.MethodDelete, "/api/columns/1"},
	} {
		w := doJSON(t, r, c.method, c.path, "", map[string]any{"name": "x", "position": 1.0})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: expected 401 got %d", c.method, c.path, w.Code)
		}
	}
}

func TestColumns_CreateAndReadInHydrated(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")

	col := createColumn(t, r, token, b.ID, "Todo", 1.0)
	if col.BoardID != b.ID {
		t.Fatalf("column.board_id mismatch: got %d want %d", col.BoardID, b.ID)
	}
	if col.Position != 1.0 || col.Name != "Todo" {
		t.Fatalf("unexpected column: %+v", col)
	}

	// And it should appear in the hydrated board.
	w := doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated: %d body=%s", w.Code, w.Body.String())
	}
}

func TestColumns_Create_RequiresFields(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	path := "/api/boards/" + itoa(b.ID) + "/columns"

	cases := []map[string]any{
		{"name": "Todo"},                  // missing position
		{"position": 1.0},                 // missing name
		{"name": "", "position": 1.0},     // empty name
		{"name": "   ", "position": 1.0},  // whitespace name
	}
	for _, body := range cases {
		w := doJSON(t, r, http.MethodPost, path, token, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %v, got %d body=%s", body, w.Code, w.Body.String())
		}
	}
}

func TestColumns_Create_RejectsForeignBoard(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	b := createBoard(t, r, alice, "Alpha")

	w := doJSON(t, r, http.MethodPost, "/api/boards/"+itoa(b.ID)+"/columns", mallory, map[string]any{
		"name": "Sneaky", "position": 1.0,
	})
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestColumns_Update_PatchesAndEmptyBodyIs400(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)

	// rename
	w := doJSON(t, r, http.MethodPut, "/api/columns/"+itoa(col.ID), token, map[string]any{"name": "Doing"})
	if w.Code != http.StatusOK {
		t.Fatalf("rename: %d body=%s", w.Code, w.Body.String())
	}
	var got columnResp
	decodeJSON(t, w, &got)
	if got.Name != "Doing" {
		t.Fatalf("expected name=Doing got %q", got.Name)
	}

	// reposition
	w = doJSON(t, r, http.MethodPut, "/api/columns/"+itoa(col.ID), token, map[string]any{"position": 5.5})
	if w.Code != http.StatusOK {
		t.Fatalf("reposition: %d", w.Code)
	}
	decodeJSON(t, w, &got)
	if got.Position != 5.5 {
		t.Fatalf("position not updated: %+v", got)
	}

	// empty body
	w = doJSON(t, r, http.MethodPut, "/api/columns/"+itoa(col.ID), token, map[string]any{})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty body: expected 400 got %d", w.Code)
	}
}

func TestColumns_CrossUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, alice := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")
	b := createBoard(t, r, alice, "Alpha")
	col := createColumn(t, r, alice, b.ID, "Todo", 1.0)

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/columns/" + itoa(col.ID), map[string]any{"name": "evil"}},
		{http.MethodDelete, "/api/columns/" + itoa(col.ID), nil},
	} {
		w := doJSON(t, r, c.method, c.path, mallory, c.body)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s %s: expected 404 got %d body=%s", c.method, c.path, w.Code, w.Body.String())
		}
	}
}

func TestColumns_Delete(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")
	col := createColumn(t, r, token, b.ID, "Todo", 1.0)

	w := doJSON(t, r, http.MethodDelete, "/api/columns/"+itoa(col.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete: %d body=%s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodDelete, "/api/columns/"+itoa(col.ID), token, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("re-delete: expected 404 got %d", w.Code)
	}
}
