package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	password := "TestPassword123!"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	if hash == password {
		t.Fatal("password was stored as plaintext")
	}

	match, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}

	if !match {
		t.Fatal("expected password verification to succeed")
	}
}

func TestVerifyWrongPassword(t *testing.T) {
	hash, err := HashPassword("CorrectPassword123!")
	if err != nil {
		t.Fatal(err)
	}

	match, err := VerifyPassword("WrongPassword123!", hash)
	if err != nil {
		t.Fatal(err)
	}

	if match {
		t.Fatal("expected incorrect password verification to fail")
	}
}

func TestHashPasswordEmpty(t *testing.T) {
	_, err := HashPassword("")
	if err == nil {
		t.Fatal("expected empty password to return an error")
	}
}

func TestVerifyMalformedHash(t *testing.T) {
	_, err := VerifyPassword("password", "invalid-hash")
	if err == nil {
		t.Fatal("expected malformed hash to return an error")
	}
}
