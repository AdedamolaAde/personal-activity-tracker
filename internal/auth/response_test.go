package auth

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

type testEnvelope[T any] struct {
	Data T `json:"data"`
	Meta struct {
		RequestID string `json:"request_id"`
	} `json:"meta"`
}

func decodeResponseData[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()

	var envelope testEnvelope[T]
	if err := json.NewDecoder(recorder.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	return envelope.Data
}
