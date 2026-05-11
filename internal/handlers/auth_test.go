package handlers

import (
	"net/http"
	"testing"
)

func TestRegister_Success(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	w := doJSON(t, r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email":    "Alice@Example.com",
		"password": "hunter22",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}

	var out authResp
	decodeJSON(t, w, &out)
	if out.Token == "" {
		t.Fatal("missing token")
	}
	if out.User.Email != "alice@example.com" {
		t.Fatalf("email not lowercased: %q", out.User.Email)
	}
	if out.User.ID == 0 {
		t.Fatal("missing user id")
	}
}

func TestRegister_Duplicate(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	registerUser(t, r, "dup@example.com", "hunter22")

	w := doJSON(t, r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email":    "dup@example.com",
		"password": "hunter22",
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestRegister_Validation(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	cases := []struct {
		name string
		body map[string]string
	}{
		{"empty email", map[string]string{"email": "", "password": "longenough"}},
		{"whitespace email", map[string]string{"email": "   ", "password": "longenough"}},
		{"short password", map[string]string{"email": "x@x.com", "password": "abc"}},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			w := doJSON(t, r, http.MethodPost, "/api/auth/register", "", c.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 got %d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

func TestRegister_InvalidJSON(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	w := doRaw(t, r, http.MethodPost, "/api/auth/register", "", "{not-json")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 got %d", w.Code)
	}
}

func TestLogin_Success(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	registerUser(t, r, "alice@example.com", "hunter22")

	w := doJSON(t, r, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email":    "Alice@Example.com", // login is case-insensitive on email
		"password": "hunter22",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var out authResp
	decodeJSON(t, w, &out)
	if out.Token == "" {
		t.Fatal("missing token")
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	registerUser(t, r, "alice@example.com", "hunter22")

	w := doJSON(t, r, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email":    "alice@example.com",
		"password": "WRONG",
	})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 got %d", w.Code)
	}
}

func TestLogin_UnknownUser(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))

	w := doJSON(t, r, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email":    "ghost@example.com",
		"password": "whatever1",
	})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestLogout_OK(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	_, token := registerUser(t, r, "alice@example.com", "hunter22")

	w := doJSON(t, r, http.MethodPost, "/api/auth/logout", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", w.Code, w.Body.String())
	}
}

func TestLogout_RequiresAuth(t *testing.T) {
	r := newTestRouter(t, newTestDB(t))
	w := doJSON(t, r, http.MethodPost, "/api/auth/logout", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 got %d", w.Code)
	}
}
