package idempotency

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/requestmeta"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type middlewareStoreMock struct {
	getFn        func(context.Context, generateddb.GetIdempotencyKeyParams) (generateddb.IdempotencyKey, error)
	createFn     func(context.Context, generateddb.CreateIdempotencyKeyParams) error
	deleteFn     func(context.Context, pgtype.Timestamptz) error
	createCalled bool
	lastKey      string
	lastStatus   int
	lastBody     []byte
}

func (m *middlewareStoreMock) GetIdempotencyKey(
	ctx context.Context,
	p generateddb.GetIdempotencyKeyParams,
) (generateddb.IdempotencyKey, error) {
	if m.getFn != nil {
		return m.getFn(ctx, p)
	}
	return generateddb.IdempotencyKey{}, pgx.ErrNoRows
}

func (m *middlewareStoreMock) CreateIdempotencyKey(
	ctx context.Context,
	p generateddb.CreateIdempotencyKeyParams,
) error {
	m.createCalled = true
	m.lastKey = p.Key
	m.lastStatus = 0
	if p.ResponseStatus != nil {
		m.lastStatus = int(*p.ResponseStatus)
	}
	m.lastBody = p.ResponseBody
	if m.createFn != nil {
		return m.createFn(ctx, p)
	}
	return nil
}

func (m *middlewareStoreMock) DeleteExpiredIdempotencyKeys(
	ctx context.Context,
	cutoff pgtype.Timestamptz,
) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, cutoff)
	}
	return nil
}

const testUserID = "00000000-0000-0000-0000-000000000001"

func withUserID(r *http.Request) *http.Request {
	info := &requestmeta.Info{RequestID: "test", UserID: testUserID}
	return r.WithContext(requestmeta.NewContext(r.Context(), info))
}

func TestMiddlewarePassesThroughGet(t *testing.T) {
	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	svc := NewService(&middlewareStoreMock{})
	mw := Middleware(svc)(next)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/applications", nil)
	req.Header.Set(HeaderName, "key-1")
	req = withUserID(req)

	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if !handlerCalled {
		t.Fatal("handler should be called for GET requests")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestMiddlewarePassesThroughWithoutKey(t *testing.T) {
	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusCreated)
	})

	svc := NewService(&middlewareStoreMock{})
	mw := Middleware(svc)(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	req = withUserID(req)

	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if !handlerCalled {
		t.Fatal("handler should be called when no idempotency key is sent")
	}
}

func TestMiddlewareCacheMissExecutesAndStores(t *testing.T) {
	store := &middlewareStoreMock{}
	svc := NewService(store)

	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"app-1"}}`))
	})

	mw := Middleware(svc)(next)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/applications",
		strings.NewReader(`{"role_title":"Engineer"}`),
	)
	req.Header.Set(HeaderName, "key-1")
	req = withUserID(req)

	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if !handlerCalled {
		t.Fatal("handler should be called on cache miss")
	}
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}
	if !store.createCalled {
		t.Fatal("response should be stored after cache miss")
	}
	if store.lastKey != "key-1" {
		t.Fatalf("expected key key-1, got %q", store.lastKey)
	}
	if store.lastStatus != http.StatusCreated {
		t.Fatalf("expected status 201, got %d", store.lastStatus)
	}
	if !strings.Contains(string(store.lastBody), `"app-1"`) {
		t.Fatalf("expected body to contain app-1, got %s", store.lastBody)
	}
}

func TestMiddlewareCacheHitReplaysWithoutHandler(t *testing.T) {
	stored := generateddb.IdempotencyKey{
		UserID:         pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
		Key:            "key-1",
		RequestHash:    "hash-abc",
		ResponseStatus: int32Ptr(201),
		ResponseBody:   []byte(`{"data":{"id":"cached"}}`),
		CreatedAt:      pgtype.Timestamptz{},
	}
	store := &middlewareStoreMock{
		getFn: func(context.Context, generateddb.GetIdempotencyKeyParams) (generateddb.IdempotencyKey, error) {
			return stored, nil
		},
	}
	svc := NewService(store)

	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware(svc)(next)

	// The request body must match the stored hash for cache hit.
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/applications",
		strings.NewReader(`{"role_title":"Engineer"}`),
	)
	req.Header.Set(HeaderName, "key-1")
	req = withUserID(req)

	// Override hash by computing the expected one for this body.
	bodyHash := HashRequest(http.MethodPost, "/api/v1/applications", []byte(`{"role_title":"Engineer"}`))
	stored.RequestHash = bodyHash

	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if handlerCalled {
		t.Fatal("handler should NOT be called on cache hit")
	}
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"cached"`) {
		t.Fatalf("expected cached body, got %s", w.Body.String())
	}
	if w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected application/json content type, got %q", w.Header().Get("Content-Type"))
	}
}

func TestMiddlewareCacheHitDifferentBodyReturnsConflict(t *testing.T) {
	store := &middlewareStoreMock{
		getFn: func(context.Context, generateddb.GetIdempotencyKeyParams) (generateddb.IdempotencyKey, error) {
			return generateddb.IdempotencyKey{
				Key:            "key-1",
				RequestHash:    "hash-original",
				ResponseStatus: int32Ptr(201),
				ResponseBody:   []byte(`{"data":{"id":"original"}}`),
			}, nil
		},
	}
	svc := NewService(store)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be called for key mismatch")
	})

	mw := Middleware(svc)(next)

	// Send a different body than the stored hash.
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/applications",
		strings.NewReader(`{"role_title":"Different"}`),
	)
	req.Header.Set(HeaderName, "key-1")
	req = withUserID(req)

	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMiddlewareNoAuthenticatedUserPassesThrough(t *testing.T) {
	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})

	svc := NewService(&middlewareStoreMock{})
	mw := Middleware(svc)(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	req.Header.Set(HeaderName, "key-1")
	// No user ID in context

	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if !handlerCalled {
		t.Fatal("handler should be called when no authenticated user")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}
