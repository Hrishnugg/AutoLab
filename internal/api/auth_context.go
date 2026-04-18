package api

import "context"

// operatorNameCtxKey is the request-context key that the admin-token
// middleware uses to advertise the resolved operator name to downstream
// handlers. Kept unexported + typed so it cannot collide with any other
// package's context keys.
type operatorNameCtxKeyT struct{}

var operatorNameCtxKey = operatorNameCtxKeyT{}

// WithOperatorName returns a derived context carrying the resolved
// operator name. Called only by the admin-token middleware.
func WithOperatorName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, operatorNameCtxKey, name)
}

// OperatorNameFromContext returns the resolved operator name for an
// authenticated admin request, or "" if the request didn't go through
// the admin-token middleware. Handlers should default to "system" or a
// payload-provided actor when this returns empty.
func OperatorNameFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(operatorNameCtxKey).(string); ok {
		return v
	}
	return ""
}
