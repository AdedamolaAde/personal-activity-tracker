package tracker

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseETagVersion(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int32
		wantErr bool
	}{
		{name: "valid version", input: `"3"`, want: 3},
		{name: "valid larger version", input: `"42"`, want: 42},
		{name: "missing quotes", input: "3", wantErr: true},
		{name: "empty version", input: `""`, wantErr: true},
		{name: "zero version", input: `"0"`, wantErr: true},
		{name: "negative version", input: `"-1"`, wantErr: true},
		{name: "weak ETag", input: `W/"3"`, wantErr: true},
		{name: "wildcard", input: "*", wantErr: true},
		{name: "multiple ETags", input: `"3", "4"`, wantErr: true},
		{name: "non-numeric version", input: `"abc"`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseETagVersion(tt.input)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.want {
				t.Fatalf("got version %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRequireIfMatch(t *testing.T) {
	tests := []struct {
		name        string
		header      string
		wantStatus  int
		wantOK      bool
		wantVersion int32
	}{
		{
			name:        "valid header",
			header:      `"5"`,
			wantOK:      true,
			wantVersion: 5,
		},
		{
			name:       "missing header",
			wantStatus: http.StatusPreconditionRequired,
		},
		{
			name:       "invalid header",
			header:     "invalid",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPatch, "/", nil)

			if tt.header != "" {
				request.Header.Set("If-Match", tt.header)
			}

			recorder := httptest.NewRecorder()

			version, ok := requireIfMatch(recorder, request)

			if ok != tt.wantOK {
				t.Fatalf("got ok=%v, want %v", ok, tt.wantOK)
			}

			if tt.wantOK {
				if version != tt.wantVersion {
					t.Fatalf("got version %d, want %d", version, tt.wantVersion)
				}
				return
			}

			if recorder.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d", recorder.Code, tt.wantStatus)
			}
		})
	}
}

func TestSetETag(t *testing.T) {
	recorder := httptest.NewRecorder()

	setETag(recorder, 7)

	if got := recorder.Header().Get("ETag"); got != `"7"` {
		t.Fatalf("got ETag %q, want %q", got, `"7"`)
	}
}
