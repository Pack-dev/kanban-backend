package handlers

import (
	"bytes"
	crand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
)

const testSecret = "unit-test-secret-please-do-not-use-in-prod"

func init() {
	gin.SetMode(gin.TestMode)
}

// newTestDB returns a *sql.DB pinned to a fresh Postgres schema. Reads
// TEST_DATABASE_URL (skips the test if unset). Each test gets a `test_<rand>`
// schema; the connection's search_path is locked to that schema and the pool
// is capped to one connection so the session-level search_path can't drift.
// t.Cleanup drops the schema CASCADE at the end of the test.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; set it to a Postgres URL to run integration tests")
	}

	schema := "test_" + randHex(t, 8)

	// Create the schema using a short-lived control connection.
	setup, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open ctrl: %v", err)
	}
	if _, err := setup.Exec(fmt.Sprintf(`CREATE SCHEMA %q`, schema)); err != nil {
		_ = setup.Close()
		t.Fatalf("create schema %s: %v", schema, err)
	}
	_ = setup.Close()

	t.Cleanup(func() {
		drop, err := sql.Open("pgx", dsn)
		if err != nil {
			return
		}
		defer drop.Close()
		_, _ = drop.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS %q CASCADE`, schema))
	})

	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open test: %v", err)
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec(fmt.Sprintf(`SET search_path TO %q`, schema)); err != nil {
		_ = conn.Close()
		t.Fatalf("set search_path: %v", err)
	}
	if err := db.Migrate(conn); err != nil {
		_ = conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func randHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return hex.EncodeToString(b)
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
