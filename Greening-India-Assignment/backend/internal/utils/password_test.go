package utils

import "testing"

// Hash from scripts/seed.sql for password123 (bcrypt cost 12).
const seedPasswordHash = "$2a$12$GQGIW9cNpFO58W58Xmil5e8fDS.LY2l9NNfEN3v3Kw.2iJM97P30W"

func TestCheckPassword_seedCredentials(t *testing.T) {
	if !CheckPassword(seedPasswordHash, "password123") {
		t.Fatal("seed password should verify")
	}
}

func TestHashPassword_roundTrip(t *testing.T) {
	h, err := HashPassword("my-secret-pass")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "my-secret-pass") {
		t.Fatal("round trip failed")
	}
}
