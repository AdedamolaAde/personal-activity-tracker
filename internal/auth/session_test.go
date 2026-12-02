package auth

import (
	"testing"
)

func TestGenerateSessionToken(t *testing.T) {
	token1, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("generate first token: %v", err)
	}

	token2, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("generate second token: %v", err)
	}

	if token1 == "" {
		t.Fatal("expected a non-empty token")
	}

	if token1 == token2 {
		t.Fatal("expected unique tokens")
	}
}

func TestHashSessionToken(t *testing.T) {
	token := "test-session-token"

	hash1 := HashSessionToken(token)
	hash2 := HashSessionToken(token)

	if hash1 != hash2 {
		t.Fatal("expected the same token to produce the same hash")
	}

	if hash1 == token {
		t.Fatal("expected the hash to differ from the original token")
	}
}

func TestDifferentTokenProduceDifferentHashes(t *testing.T) {
	hash1 := HashSessionToken("token-one")
	hash2 := HashSessionToken("token-two")

	if hash1 == hash2 {
		t.Fatal("expected different tokens to produce different hashes")
	}
}
