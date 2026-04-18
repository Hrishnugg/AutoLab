package research

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// OperatorToken is the persisted metadata for a per-operator admin token.
// The raw token itself is never stored — only sha256(raw) in token_hash
// and the first 8 chars in token_prefix (non-sensitive, for UX).
type OperatorToken struct {
	ID           string     `json:"id"`
	OperatorName string     `json:"operator_name"`
	TokenPrefix  string     `json:"token_prefix"`
	CreatedAt    time.Time  `json:"created_at"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
}

// ErrOperatorTokenNotFound is returned by RevokeOperatorToken when the id
// doesn't resolve to any row.
var ErrOperatorTokenNotFound = errors.New("operator token not found")

const (
	// Token format: `op_` + 24 hex chars (96 bits of entropy after the
	// prefix). Kept short-ish so it pastes cleanly into shell env vars.
	operatorTokenRandomBytes = 12
	operatorTokenPrefixChars = 8
)

// generateOperatorToken produces a fresh `op_<24-hex>` token. Not exported;
// IssueOperatorToken is the only caller.
func generateOperatorToken() (string, error) {
	buf := make([]byte, operatorTokenRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("rand.Read: %w", err)
	}
	return "op_" + hex.EncodeToString(buf), nil
}

// hashOperatorToken returns lowercase-hex sha256(token). Used both on issue
// (to derive token_hash) and on validate (to compare the presented header
// against stored hashes).
func hashOperatorToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// IssueOperatorToken creates a new row and returns the metadata + the raw
// token. The raw token is returned exactly once at issuance time — callers
// must surface it to the operator immediately, as it cannot be recovered
// later.
func (s *Store) IssueOperatorToken(ctx context.Context, operatorName string) (OperatorToken, string, error) {
	raw, err := generateOperatorToken()
	if err != nil {
		return OperatorToken{}, "", err
	}
	hash := hashOperatorToken(raw)
	prefix := raw[:operatorTokenPrefixChars]

	var token OperatorToken
	if err := s.db.QueryRow(ctx, `
		INSERT INTO operator_tokens (operator_name, token_hash, token_prefix)
		VALUES ($1, $2, $3)
		RETURNING id::text, operator_name, token_prefix, created_at, revoked_at, last_used_at
	`, operatorName, hash, prefix).Scan(
		&token.ID, &token.OperatorName, &token.TokenPrefix,
		&token.CreatedAt, &token.RevokedAt, &token.LastUsedAt,
	); err != nil {
		return OperatorToken{}, "", fmt.Errorf("insert operator_token: %w", err)
	}
	return token, raw, nil
}

// ListOperatorTokens returns all tokens (active and revoked), newest first.
func (s *Store) ListOperatorTokens(ctx context.Context) ([]OperatorToken, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id::text, operator_name, token_prefix, created_at, revoked_at, last_used_at
		FROM operator_tokens
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("query operator_tokens: %w", err)
	}
	defer rows.Close()

	tokens := []OperatorToken{}
	for rows.Next() {
		var t OperatorToken
		if err := rows.Scan(
			&t.ID, &t.OperatorName, &t.TokenPrefix,
			&t.CreatedAt, &t.RevokedAt, &t.LastUsedAt,
		); err != nil {
			return nil, fmt.Errorf("scan operator_token: %w", err)
		}
		tokens = append(tokens, t)
	}
	return tokens, rows.Err()
}

// RevokeOperatorToken soft-deletes the row (sets revoked_at = NOW()).
// Returns ErrOperatorTokenNotFound if no row matches the id. Already-
// revoked rows are a no-op (revoked_at is preserved; we don't overwrite).
func (s *Store) RevokeOperatorToken(ctx context.Context, id string) error {
	ct, err := s.db.Exec(ctx, `
		UPDATE operator_tokens
		SET revoked_at = NOW()
		WHERE id::text = $1 AND revoked_at IS NULL
	`, id)
	if err != nil {
		return fmt.Errorf("update operator_token: %w", err)
	}
	if ct.RowsAffected() == 0 {
		// Either the row doesn't exist or was already revoked. Disambiguate:
		// we only error on truly-missing rows.
		var exists bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM operator_tokens WHERE id::text = $1)`, id).Scan(&exists); err != nil {
			return fmt.Errorf("check operator_token existence: %w", err)
		}
		if !exists {
			return ErrOperatorTokenNotFound
		}
	}
	return nil
}

// ValidateOperatorToken resolves a presented raw token to the issuing
// operator name. Returns (name, true) on match, ("", false) otherwise.
// Side effect: updates last_used_at on match (best-effort; logs but doesn't
// fail the validation if the update fails).
//
// Uses subtle.ConstantTimeCompare on the hash for defense against timing
// side channels in principle, though the sha256 pre-hash already dominates
// the comparison cost.
func (s *Store) ValidateOperatorToken(ctx context.Context, raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	hash := hashOperatorToken(raw)
	var id, operatorName, storedHash string
	err := s.db.QueryRow(ctx, `
		SELECT id::text, operator_name, token_hash
		FROM operator_tokens
		WHERE token_hash = $1 AND revoked_at IS NULL
	`, hash).Scan(&id, &operatorName, &storedHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false
	}
	if err != nil {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(hash), []byte(storedHash)) != 1 {
		return "", false
	}
	// Fire-and-forget last-used bump. Losing this is harmless.
	_, _ = s.db.Exec(ctx, `UPDATE operator_tokens SET last_used_at = NOW() WHERE id::text = $1`, id)
	return operatorName, true
}
