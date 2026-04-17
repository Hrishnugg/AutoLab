package api

import (
	"encoding/json"
	"net/http"
)

// Error codes used across HTTP responses. Frontend maps these to human-readable
// messages in web/src/lib/format.ts formatApiError().
const (
	ErrInternalError         = "internal_error"
	ErrNotImplemented        = "not_implemented"
	ErrInvalidJSON           = "invalid_json"
	ErrNotFound              = "not_found"
	ErrDatabaseNotConfigured = "database_not_configured"
	ErrMissingQuery          = "missing_query"
	ErrMissingParam          = "missing_param"
	ErrInvalidParam          = "invalid_param"
	ErrProviderUnavailable   = "provider_unavailable"
	ErrForbidden             = "forbidden"
	ErrConflict              = "conflict"
)

// ErrorResponse is the wire format for all error responses.
// The `error` field is preserved for backward compatibility with older
// frontend builds that read `body.error` directly.
type ErrorResponse struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Error   string         `json:"error"`
	Details map[string]any `json:"details,omitempty"`
}

// writeError sends a structured error response. code should be one of the
// Err* constants; message is the human-readable explanation (may be empty,
// in which case the code is used).
func writeError(w http.ResponseWriter, statusCode int, code, message string, details ...map[string]any) {
	if message == "" {
		message = code
	}
	resp := ErrorResponse{
		Code:    code,
		Message: message,
		Error:   code,
	}
	if len(details) > 0 {
		resp.Details = details[0]
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		// Last-ditch fallback; client already has a 5xx status.
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
