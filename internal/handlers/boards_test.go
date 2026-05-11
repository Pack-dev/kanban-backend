package handlers

import (
	"encoding/json"
	"net/http"
	"testing"
)

// boardResp mirrors the bare-board shape returned by POST/PUT/GET-single.
type boardResp struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Position  float64 `json:"position"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type listBoardsResp struct {
	Boards []boardResp `json:"boards"`
}

// createBoard is a small helper used across board / column / card tests.
func createBoard(t *testing.T, r http.Handler, token, name string) boardResp {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/boards", token, map[string]string{"name": name})
	if w.Code != http.StatusCreated {
		t.Fatalf("create board %q: status=%d body=%s", name, w.Code, w.Body.String())
	}
	var b boardResp
	decodeJSON(t, w, &b)
	return b
}

func TestBoards_RequireAuth(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	for _, c := range []struct {
		method, path string
	}{
		{http.MethodGet, "/api/boards"},
		{http.MethodPost, "/api/boards"},
		{http.MethodGet, "/api/boards/1"},
		{http.MethodPut, "/api/boards/1"},
		{http.MethodDelete, "/api/boards/1"},
	} {
		w := doJSON(t, r, c.method, c.path, "", map[string]string{"name": "x"})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: expected 401 got %d", c.method, c.path, w.Code)
		}
	}
}

func TestBoards_CreateAndList(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")

	a := createBoard(t, r, token, "Alpha")
	b := createBoard(t, r, token, "Beta")
	if a.Position != 1.0 {
		t.Fatalf("expected first board position 1.0, got %v", a.Position)
	}
	if b.Position != 2.0 {
		t.Fatalf("expected second board position 2.0, got %v", b.Position)
	}
	if a.ID == 0 || b.ID == 0 || a.ID == b.ID {
		t.Fatalf("ids: %d %d", a.ID, b.ID)
	}

	w := doJSON(t, r, http.MethodGet, "/api/boards", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list: status=%d body=%s", w.Code, w.Body.String())
	}
	var list listBoardsResp
	decodeJSON(t, w, &list)
	if len(list.Boards) != 2 {
		t.Fatalf("expected 2 boards, got %d", len(list.Boards))
	}
	if list.Boards[0].ID != a.ID || list.Boards[1].ID != b.ID {
		t.Fatalf("ordering wrong: %+v", list.Boards)
	}
}

func TestBoards_Create_RequiresName(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")

	for _, body := range []map[string]string{
		{},
		{"name": ""},
		{"name": "   "},
	} {
		w := doJSON(t, r, http.MethodPost, "/api/boards", token, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for body %v, got %d body=%s", body, w.Code, w.Body.String())
		}
	}
}

func TestBoards_GetHydrated_EmptyShape(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")

	b := createBoard(t, r, token, "Alpha")

	w := doJSON(t, r, http.MethodGet, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("hydrated get: status=%d body=%s", w.Code, w.Body.String())
	}
	// Decode as map so we can assert array-not-null for columns / labels even
	// when they're empty (the JSON contract requires `[]`, not `null`).
	var raw map[string]json.RawMessage
	decodeJSON(t, w, &raw)
	if string(raw["columns"]) != "[]" {
		t.Fatalf("expected columns=[], got %q", string(raw["columns"]))
	}
	if string(raw["labels"]) != "[]" {
		t.Fatalf("expected labels=[], got %q", string(raw["labels"]))
	}
}

func TestBoards_Update_PatchesIndividualFields(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")

	// name only
	w := doJSON(t, r, http.MethodPut, "/api/boards/"+itoa(b.ID), token, map[string]any{"name": "Renamed"})
	if w.Code != http.StatusOK {
		t.Fatalf("rename: %d body=%s", w.Code, w.Body.String())
	}
	var got boardResp
	decodeJSON(t, w, &got)
	if got.Name != "Renamed" || got.Position != 1.0 {
		t.Fatalf("unexpected after rename: %+v", got)
	}

	// position only
	w = doJSON(t, r, http.MethodPut, "/api/boards/"+itoa(b.ID), token, map[string]any{"position": 17.5})
	if w.Code != http.StatusOK {
		t.Fatalf("reposition: %d body=%s", w.Code, w.Body.String())
	}
	decodeJSON(t, w, &got)
	if got.Position != 17.5 || got.Name != "Renamed" {
		t.Fatalf("unexpected after reposition: %+v", got)
	}
}

func TestBoards_Update_EmptyBodyIs400(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")

	w := doJSON(t, r, http.MethodPut, "/api/boards/"+itoa(b.ID), token, map[string]any{})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty body: expected 400 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestBoards_Update_EmptyNameIs400(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")

	w := doJSON(t, r, http.MethodPut, "/api/boards/"+itoa(b.ID), token, map[string]any{"name": "   "})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("blank name: expected 400 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestBoards_Delete(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")
	b := createBoard(t, r, token, "Alpha")

	w := doJSON(t, r, http.MethodDelete, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete: %d body=%s", w.Code, w.Body.String())
	}
	var ok map[string]bool
	decodeJSON(t, w, &ok)
	if !ok["ok"] {
		t.Fatalf("expected ok=true, got %v", ok)
	}

	// Second delete returns 404.
	w = doJSON(t, r, http.MethodDelete, "/api/boards/"+itoa(b.ID), token, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("re-delete: expected 404 got %d", w.Code)
	}
}

func TestBoards_CrossUserIs404(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, aliceTok := registerUser(t, r, "alice@example.com", "hunter22")
	_, mallory := registerUser(t, r, "mallory@example.com", "hunter22")

	b := createBoard(t, r, aliceTok, "Alpha")

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/boards/" + itoa(b.ID), nil},
		{http.MethodPut, "/api/boards/" + itoa(b.ID), map[string]any{"name": "evil"}},
		{http.MethodDelete, "/api/boards/" + itoa(b.ID), nil},
	} {
		w := doJSON(t, r, c.method, c.path, mallory, c.body)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s %s: expected 404 got %d body=%s", c.method, c.path, w.Code, w.Body.String())
		}
	}

	// And Alice's list never includes Mallory's boards.
	createBoard(t, r, mallory, "M-Only")
	w := doJSON(t, r, http.MethodGet, "/api/boards", aliceTok, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("alice list: %d body=%s", w.Code, w.Body.String())
	}
	var list listBoardsResp
	decodeJSON(t, w, &list)
	if len(list.Boards) != 1 || list.Boards[0].Name != "Alpha" {
		t.Fatalf("alice should only see her own board, got %+v", list.Boards)
	}
}

func TestBoards_NotFoundForUnknownID(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")

	w := doJSON(t, r, http.MethodGet, "/api/boards/9999", token, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d", w.Code)
	}
}

// itoa keeps the test files free of strconv noise on path construction.
func itoa(v int64) string {
	return jsonNumber(v)
}

func jsonNumber(v int64) string {
	// Tiny dependency-free int->string.
	if v == 0 {
		return "0"
	}
	neg := false
	if v < 0 {
		neg = true
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
