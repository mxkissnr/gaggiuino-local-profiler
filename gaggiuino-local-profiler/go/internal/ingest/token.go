package ingest

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// tokenPrefix lets a person, or a secret scanner, recognise a machine token.
const tokenPrefix = "glpm_"

type tokenStore struct{ db *sql.DB }

// hashToken needs no salt or slow hash: a token is 32 random bytes.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// create gives the machine a new token and ends its old one. Only the hash is
// stored, so the token can be shown this once.
func (s tokenStore) create(m *machines.Machine) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("ingest: creating token: %w", err)
	}
	token := tokenPrefix + hex.EncodeToString(raw)
	if _, err := s.db.Exec(`INSERT INTO ingest_tokens (machine_id, machine_created_at, token_hash, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (machine_id) DO UPDATE SET machine_created_at = excluded.machine_created_at,
			token_hash = excluded.token_hash, created_at = excluded.created_at`,
		m.ID, m.CreatedAt, hashToken(token), time.Now().UnixMilli()); err != nil {
		return "", fmt.Errorf("ingest: storing token of machine %d: %w", m.ID, err)
	}
	return token, nil
}

// createdAt returns when the machine's token was created, nil without one.
func (s tokenStore) createdAt(m *machines.Machine) (*int64, error) {
	var at int64
	err := s.db.QueryRow(`SELECT created_at FROM ingest_tokens WHERE machine_id = ? AND machine_created_at = ?`, m.ID, m.CreatedAt).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ingest: reading token of machine %d: %w", m.ID, err)
	}
	return &at, nil
}

// machine returns the machine a request's bearer token belongs to, 0 for a
// missing or unknown one. The machine must still be the one the token was
// made for: same id, same creation time, still of type "other".
func (s tokenStore) machine(r *http.Request) (id int64, enabled bool, err error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !strings.EqualFold(scheme, "Bearer") || !strings.HasPrefix(token, tokenPrefix) {
		return 0, false, nil
	}
	err = s.db.QueryRow(`SELECT m.id, m.enabled FROM ingest_tokens t
		JOIN machines m ON m.id = t.machine_id AND m.created_at = t.machine_created_at AND m.type = ?
		WHERE t.token_hash = ?`, machines.TypeOther, hashToken(token)).Scan(&id, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("ingest: checking token: %w", err)
	}
	return id, enabled, nil
}
