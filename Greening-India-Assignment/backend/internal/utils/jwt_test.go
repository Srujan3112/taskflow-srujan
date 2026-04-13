package utils

import (
	"testing"

	"github.com/google/uuid"
)

func TestSignAndParseJWT(t *testing.T) {
	secret := "test-secret-key-for-jwt-signing"
	id := uuid.MustParse("a0000000-0000-4000-8000-000000000099")
	tok, err := SignJWT(secret, id, "a@b.com")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseJWT(secret, tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != id || claims.Email != "a@b.com" {
		t.Fatalf("claims mismatch: %+v", claims)
	}
}

func TestParseJWT_wrongSecret(t *testing.T) {
	tok, _ := SignJWT("secret-a", uuid.New(), "x@y.com")
	_, err := ParseJWT("secret-b", tok)
	if err == nil {
		t.Fatal("expected error")
	}
}
