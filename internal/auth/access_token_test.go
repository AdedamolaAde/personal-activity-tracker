package auth

import (
	"testing"
)

func TestGenerateAccessTOken(t *testing.T) {
	token, err := GenerateAccessToken()
	if err != nil {
		t.Fatalf("GenerateAccessToken() error = %v", err)
	}

	if token == "" {
		t.Fatal("expected a non-empty token")
	}

	if len(token) != 43 {
		t.Errorf("expected token length 43, got %d", len(token))
	}

	anotherToken, err := GenerateAccessToken()
	if err != nil {
		t.Fatalf("GenerateAccessToken() erro = %v", err)
	}

	if token == anotherToken {
		t.Fatal("expected independently generated tokens to be different")
	}
}

func TestHashAccessToken(t *testing.T) {
	token := "test-access-token"

	hash, err := HashAccessToken(token)
	if err != nil {
		t.Fatalf("HashAccessToken() err = %v", err)
	}

	if len(hash) != 64 {
		t.Errorf("expected hash length 64, got %d", len(hash))
	}

	anotherHash, err := HashAccessToken(token)
	if err != nil {
		t.Fatalf("HashAccessToken() error = %v", err)
	}

	if hash != anotherHash {
		t.Fatal("expected the same token to produce the same hash")
	}

	differentHash, err := HashAccessToken("different-access-token")
	if err != nil {
		t.Fatalf("HashAccessToken() error = %v", err)
	}

	if hash == differentHash {
		t.Fatal("expected diffeent token to produce different hashes")
	}
}
