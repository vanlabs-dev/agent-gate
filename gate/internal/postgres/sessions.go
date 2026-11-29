package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vanlabs-dev/agent-gate/gate/internal/inbox"
)

var _ inbox.Sessions = (*Store)(nil)

// idHash is the stored key of a cookie value. A database read does not give a
// usable cookie.
func idHash(id string) string {
	h := sha256.Sum256([]byte(id))
	return hex.EncodeToString(h[:])
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func insertSession(ctx context.Context, tx pgx.Tx, s inbox.Session, now time.Time) error {
	if _, err := tx.Exec(ctx, `DELETE FROM inbox_sessions WHERE expires_at <= $1`, now); err != nil {
		return err
	}
	var claims []byte
	if s.Claims != nil {
		var err error
		if claims, err = json.Marshal(s.Claims); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO inbox_sessions
		(id_hash, approver, claims, csrf, state, nonce, verifier, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		idHash(s.ID), nullable(s.Approver), claims, s.CSRF, nullable(s.State), nullable(s.Nonce), nullable(s.Verifier),
		s.Created, s.Expires)
	return err
}

// CreateSession implements inbox.Sessions.
func (s *Store) CreateSession(ctx context.Context, sess inbox.Session, now time.Time) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return insertSession(ctx, tx, sess, now) })
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	return nil
}

// Session implements inbox.Sessions.
func (s *Store) Session(ctx context.Context, id string, now time.Time) (inbox.Session, error) {
	out := inbox.Session{ID: id}
	var approver, state, nonce, verifier *string
	var claims []byte
	err := s.pool.QueryRow(ctx, `SELECT approver, claims, csrf, state, nonce, verifier, created_at, expires_at
		FROM inbox_sessions WHERE id_hash = $1 AND expires_at > $2`, idHash(id), now).
		Scan(&approver, &claims, &out.CSRF, &state, &nonce, &verifier, &out.Created, &out.Expires)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return inbox.Session{}, inbox.ErrNoSession
	case err != nil:
		return inbox.Session{}, fmt.Errorf("postgres: %w", err)
	}
	for _, p := range []struct {
		dst *string
		src *string
	}{{&out.Approver, approver}, {&out.State, state}, {&out.Nonce, nonce}, {&out.Verifier, verifier}} {
		if p.src != nil {
			*p.dst = *p.src
		}
	}
	if claims != nil {
		if err := json.Unmarshal(claims, &out.Claims); err != nil {
			return inbox.Session{}, fmt.Errorf("postgres: %w", err)
		}
	}
	return out, nil
}

// RotateSession implements inbox.Sessions.
func (s *Store) RotateSession(ctx context.Context, oldID string, sess inbox.Session, now time.Time) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM inbox_sessions WHERE id_hash = $1 AND expires_at > $2`, idHash(oldID), now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return inbox.ErrNoSession
		}
		return insertSession(ctx, tx, sess, now)
	})
	if errors.Is(err, inbox.ErrNoSession) {
		return err
	}
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	return nil
}

// DeleteSession implements inbox.Sessions.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM inbox_sessions WHERE id_hash = $1`, idHash(id)); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	return nil
}
