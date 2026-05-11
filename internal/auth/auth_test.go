package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "auth-pkg-test-secret"

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("hunter22")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "hunter22" {
		t.Fatal("password not hashed")
	}
	if !CheckPassword(hash, "hunter22") {
		t.Fatal("correct password rejected")
	}
	if CheckPassword(hash, "WRONG") {
		t.Fatal("wrong password accepted")
	}
}

func TestIssueAndParseToken_RoundTrip(t *testing.T) {
	tok, err := IssueToken(testSecret, 7, "alice@example.com", "admin")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken(testSecret, tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.UserID != 7 {
		t.Fatalf("uid = %d, want 7", claims.UserID)
	}
	if claims.Email != "alice@example.com" {
		t.Fatalf("email = %q", claims.Email)
	}
	if claims.Role != "admin" {
		t.Fatalf("role = %q, want admin", claims.Role)
	}
}

func TestParseToken_WrongSecret(t *testing.T) {
	tok, err := IssueToken(testSecret, 1, "x@x.com", "user")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken("different-secret", tok); err == nil {
		t.Fatal("expected error for wrong secret")
	}
}

func TestParseToken_Garbage(t *testing.T) {
	if _, err := ParseToken(testSecret, "not.a.jwt"); err == nil {
		t.Fatal("expected error for garbage token")
	}
}

func TestParseToken_Expired(t *testing.T) {
	// Manually mint an expired token to avoid waiting in tests.
	claims := Claims{
		UserID: 1,
		Email:  "x@x.com",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken(testSecret, signed); err == nil {
		t.Fatal("expected error for expired token")
	}
}

func TestParseToken_WrongAlgorithm(t *testing.T) {
	// "none" algorithm: signing method that bypasses HMAC. Our parser
	// only accepts SigningMethodHMAC, so this must be rejected.
	claims := Claims{
		UserID: 1,
		Email:  "x@x.com",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	signed, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken(testSecret, signed); err == nil {
		t.Fatal("expected error for 'none' algorithm")
	}
}
