package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
)

const testSecret = "unit-test-secret-please-do-not-use-in-prod"

func init() {
	gin.SetMode(gin.TestMode)
}

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// newTestRouter builds the *exact* same route table as cmd/server/main.go via
// the shared RegisterRoutes helper. Keep tests and prod wiring in lockstep —
// the previous duplication was a foot-gun.
func newTestRouter(t *testing.T, conn *sql.DB) *gin.Engine {
	t.Helper()
	r := gin.New()
	RegisterRoutes(r, conn, testSecret)
	return r
}

func doJSON(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != nil {
		buf := new(bytes.Buffer)
		if err := json.NewEncoder(buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
		reader = buf
	}

	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func doRaw(t *testing.T, h http.Handler, method, path, token, rawBody string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(rawBody))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func decodeJSON(t *testing.T, w *httptest.ResponseRecorder, out any) {
	t.Helper()
	if err := json.NewDecoder(w.Body).Decode(out); err != nil {
		t.Fatalf("decode body: %v (body=%q)", err, w.Body.String())
	}
}

type authResp struct {
	Token string `json:"token"`
	User  struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
		Role  string `json:"role"`
	} `json:"user"`
}

// registerUser creates a user via the API and returns its id + bearer token.
func registerUser(t *testing.T, r http.Handler, email, password string) (int64, string) {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email":    email,
		"password": password,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("register %s: status=%d body=%s", email, w.Code, w.Body.String())
	}
	var out authResp
	decodeJSON(t, w, &out)
	if out.Token == "" || out.User.ID == 0 {
		t.Fatalf("register %s returned empty token/id: %+v", email, out)
	}
	return out.User.ID, out.Token
}
