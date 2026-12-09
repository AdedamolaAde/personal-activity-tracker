// Package requestmeta carries per-request metadata through a request context
// without coupling authentication to logging or metrics.
package requestmeta

import "context"

type Info struct {
	RequestID string
	UserID    string
}

type contextKey struct{}

// NewContext stores a mutable Info pointer for the request. A request owns its
// pointer exclusively, so middleware can read fields written by handlers after
// the handler returns.
func NewContext(ctx context.Context, info *Info) context.Context {
	return context.WithValue(ctx, contextKey{}, info)
}

// FromContext returns the request metadata, or nil for a request that bypassed
// the middleware chain.
func FromContext(ctx context.Context) *Info {
	info, _ := ctx.Value(contextKey{}).(*Info)
	return info
}

// SetUserID records the authenticated user on the request. It is a no-op when
// the request was not tagged by the request-id middleware.
func SetUserID(ctx context.Context, userID string) {
	if info := FromContext(ctx); info != nil {
		info.UserID = userID
	}
}
