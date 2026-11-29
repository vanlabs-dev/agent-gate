package inbox

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"
)

// Session is one inbox session. Before sign-in it holds the OIDC state, nonce
// and PKCE verifier and no approver. After sign-in it holds the approver and
// the ID token claims.
type Session struct {
	// ID is the cookie value. A store keeps only its SHA-256.
	ID       string
	Approver string
	Claims   map[string]any
	CSRF     string
	State    string
	Nonce    string
	Verifier string
	Created  time.Time
	Expires  time.Time
}

// ErrNoSession is a cookie with no session, or with an expired one.
var ErrNoSession = errors.New("no session")

// Sessions keeps sessions.
type Sessions interface {
	// CreateSession deletes expired sessions, then stores s.
	CreateSession(ctx context.Context, s Session, now time.Time) error
	// Session returns the session of the cookie value id, or ErrNoSession
	// when there is none or it expired at now.
	Session(ctx context.Context, id string, now time.Time) (Session, error)
	// RotateSession deletes the session oldID and expired sessions, and stores
	// s, in one transaction. It returns ErrNoSession when oldID is gone.
	RotateSession(ctx context.Context, oldID string, s Session, now time.Time) error
	// DeleteSession deletes the session of the cookie value id.
	DeleteSession(ctx context.Context, id string) error
}

// randomToken returns 32 random bytes, base64url with no padding.
func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails: crypto/rand panics on failure
	return base64.RawURLEncoding.EncodeToString(b)
}
