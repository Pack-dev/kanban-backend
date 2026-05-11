package handlers

import (
	"net/http"
	"testing"
)

// First registered user gets admin role; everyone after is a regular user.
func TestRegister_FirstUserBecomesAdmin(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)

	w := doJSON(t, r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email":    "first@example.com",
		"password": "password123",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var out authResp
	decodeJSON(t, w, &out)
	if out.User.Role != "admin" {
		t.Fatalf("first user role = %q, want admin", out.User.Role)
	}

	w2 := doJSON(t, r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email":    "second@example.com",
		"password": "password123",
	})
	if w2.Code != http.StatusCreated {
		t.Fatalf("second status=%d", w2.Code)
	}
	var out2 authResp
	decodeJSON(t, w2, &out2)
	if out2.User.Role != "user" {
		t.Fatalf("second user role = %q, want user", out2.User.Role)
	}
}

func TestLogin_ReturnsRole(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	registerUser(t, r, "admin@example.com", "password123")

	w := doJSON(t, r, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email":    "admin@example.com",
		"password": "password123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("login status=%d", w.Code)
	}
	var out authResp
	decodeJSON(t, w, &out)
	if out.User.Role != "admin" {
		t.Fatalf("login role = %q, want admin", out.User.Role)
	}
}

func TestAdmin_RegularUserGets403(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	registerUser(t, r, "admin@example.com", "password123") // becomes admin
	_, userTok := registerUser(t, r, "user@example.com", "password123")

	w := doJSON(t, r, http.MethodGet, "/api/admin/users", userTok, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("regular user on /admin/users got status=%d, want 403", w.Code)
	}
}

func TestAdmin_NoTokenGets401(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	registerUser(t, r, "admin@example.com", "password123")

	w := doJSON(t, r, http.MethodGet, "/api/admin/users", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("no token got status=%d, want 401", w.Code)
	}
}

func TestAdmin_ListUsers(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	_, adminTok := registerUser(t, r, "admin@example.com", "password123")
	registerUser(t, r, "u1@example.com", "password123")
	registerUser(t, r, "u2@example.com", "password123")

	w := doJSON(t, r, http.MethodGet, "/api/admin/users", adminTok, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var out struct {
		Users []struct {
			ID         int64  `json:"id"`
			Email      string `json:"email"`
			Role       string `json:"role"`
			BoardCount int    `json:"board_count"`
		} `json:"users"`
	}
	decodeJSON(t, w, &out)
	if len(out.Users) != 3 {
		t.Fatalf("users count = %d, want 3", len(out.Users))
	}
	if out.Users[0].Role != "admin" {
		t.Fatalf("first user role = %q, want admin", out.Users[0].Role)
	}
	if out.Users[1].Role != "user" {
		t.Fatalf("second user role = %q, want user", out.Users[1].Role)
	}
}

func TestAdmin_SetRolePromoteAndDemote(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	_, adminTok := registerUser(t, r, "admin@example.com", "password123")
	targetID, _ := registerUser(t, r, "u1@example.com", "password123")

	// Promote regular user → admin
	w := doJSON(t, r, http.MethodPut, "/api/admin/users/1/role", adminTok, map[string]string{"role": "user"})
	_ = targetID
	w = doJSON(t, r, http.MethodPut,
		"/api/admin/users/"+itoa(targetID)+"/role", adminTok, map[string]string{"role": "admin"})
	if w.Code != http.StatusOK {
		t.Fatalf("promote status=%d body=%s", w.Code, w.Body.String())
	}

	// Demote back
	w = doJSON(t, r, http.MethodPut,
		"/api/admin/users/"+itoa(targetID)+"/role", adminTok, map[string]string{"role": "user"})
	if w.Code != http.StatusOK {
		t.Fatalf("demote status=%d", w.Code)
	}
}

func TestAdmin_SetRoleInvalidValue(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	_, adminTok := registerUser(t, r, "admin@example.com", "password123")
	targetID, _ := registerUser(t, r, "u1@example.com", "password123")

	w := doJSON(t, r, http.MethodPut,
		"/api/admin/users/"+itoa(targetID)+"/role", adminTok, map[string]string{"role": "superuser"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid role status=%d, want 400", w.Code)
	}
}

func TestAdmin_CannotDemoteSelf(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	adminID, adminTok := registerUser(t, r, "admin@example.com", "password123")

	w := doJSON(t, r, http.MethodPut,
		"/api/admin/users/"+itoa(adminID)+"/role", adminTok, map[string]string{"role": "user"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("self-demote status=%d, want 400", w.Code)
	}
}

func TestAdmin_CannotDeleteSelf(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	adminID, adminTok := registerUser(t, r, "admin@example.com", "password123")

	w := doJSON(t, r, http.MethodDelete, "/api/admin/users/"+itoa(adminID), adminTok, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("self-delete status=%d, want 400", w.Code)
	}
}

func TestAdmin_DeleteUserCascades(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	_, adminTok := registerUser(t, r, "admin@example.com", "password123")
	targetID, targetTok := registerUser(t, r, "u1@example.com", "password123")

	// Target creates a board.
	bw := doJSON(t, r, http.MethodPost, "/api/boards", targetTok, map[string]string{"name": "t"})
	if bw.Code != http.StatusCreated {
		t.Fatalf("target create board status=%d", bw.Code)
	}

	// Admin deletes target.
	w := doJSON(t, r, http.MethodDelete, "/api/admin/users/"+itoa(targetID), adminTok, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete user status=%d body=%s", w.Code, w.Body.String())
	}

	// Target's boards should be gone (cascade).
	var count int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM boards WHERE user_id = $1`, targetID).Scan(&count); err != nil {
		t.Fatalf("count boards: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 boards after delete, got %d", count)
	}
}

func TestAdmin_ListBoardsAcrossUsers(t *testing.T) {
	conn := newTestDB(t)
	r := newTestRouter(t, conn)
	_, adminTok := registerUser(t, r, "admin@example.com", "password123")
	_, u1Tok := registerUser(t, r, "u1@example.com", "password123")
	_, u2Tok := registerUser(t, r, "u2@example.com", "password123")
	doJSON(t, r, http.MethodPost, "/api/boards", u1Tok, map[string]string{"name": "b1"})
	doJSON(t, r, http.MethodPost, "/api/boards", u2Tok, map[string]string{"name": "b2"})

	w := doJSON(t, r, http.MethodGet, "/api/admin/boards", adminTok, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	var out struct {
		Boards []struct {
			ID        int64  `json:"id"`
			Name      string `json:"name"`
			UserEmail string `json:"user_email"`
		} `json:"boards"`
	}
	decodeJSON(t, w, &out)
	if len(out.Boards) != 2 {
		t.Fatalf("got %d boards, want 2", len(out.Boards))
	}
}

