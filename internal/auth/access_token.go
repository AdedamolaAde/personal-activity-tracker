package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
)

var ErrEmptyAccessToken = errors.New("access token cannot be empty")

func GenerateAccessToken() (string, error) {
	randomBytes := make([]byte, 32)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}

	token := base64.RawURLEncoding.EncodeToString(randomBytes)

	return token, nil
}

func HashAccessToken(token string) (string, error) {
	if token == "" {
		return "", ErrEmptyAccessToken
	}

	hash := sha256.Sum256([]byte(token))

	return hex.EncodeToString(hash[:]), nil
}
