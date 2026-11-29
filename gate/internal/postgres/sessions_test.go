//go:build pgtest

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vanlabs-dev/agent-gate/gate/internal/inbox"
)

func TestSessions(t *testing.T) {
	ctx := context.Background()
	s := open(t, 5)
	now := time.Now().UTC().Truncate(time.Microsecond)

	pre := inbox.Session{ID: "cookie-pre", CSRF: "c1", State: "st", Nonce: "no", Verifier: "ve", Created: now, Expires: now.Add(10 * time.Minute)}
	if err := s.CreateSession(ctx, pre, now); err != nil {
		t.Fatal(err)
	}
	got, err := s.Session(ctx, "cookie-pre", now)
	if err != nil || got.State != "st" || got.Nonce != "no" || got.Verifier != "ve" || got.Approver != "" || got.CSRF != "c1" {
		t.Fatalf("pre-sign-in session %+v %v", got, err)
	}

	signed := inbox.Session{ID: "cookie-new", Approver: "u1", Claims: map[string]any{"email": "h@x"}, CSRF: "c2",
		Created: now, Expires: now.Add(8 * time.Hour)}
	if err := s.RotateSession(ctx, "cookie-pre", signed, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, "cookie-pre", now); !errors.Is(err, inbox.ErrNoSession) {
		t.Fatalf("old id after rotation: %v", err)
	}
	if err := s.RotateSession(ctx, "cookie-pre", signed, now); !errors.Is(err, inbox.ErrNoSession) {
		t.Fatalf("second rotation: %v", err)
	}
	got, err = s.Session(ctx, "cookie-new", now)
	if err != nil || got.Approver != "u1" || got.Claims["email"] != "h@x" || got.State != "" {
		t.Fatalf("signed-in session %+v %v", got, err)
	}

	// Expired: treated as absent.
	if _, err := s.Session(ctx, "cookie-new", now.Add(8*time.Hour)); !errors.Is(err, inbox.ErrNoSession) {
		t.Fatalf("expired session: %v", err)
	}

	// No raw cookie value in the table.
	rows, err := s.pool.Query(ctx, `SELECT id_hash FROM inbox_sessions`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(h, "cookie") || len(h) != 64 {
			t.Fatalf("stored key %q", h)
		}
	}
	rows.Close()

	// A new /login deletes expired rows.
	later := now.Add(9 * time.Hour)
	if err := s.CreateSession(ctx, inbox.Session{ID: "cookie-later", CSRF: "c3", Created: later, Expires: later.Add(time.Minute)}, later); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM inbox_sessions`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows after a new login: %d %v", n, err)
	}

	// Sign-out.
	if err := s.DeleteSession(ctx, "cookie-later"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, "cookie-later", later); !errors.Is(err, inbox.ErrNoSession) {
		t.Fatalf("after sign-out: %v", err)
	}
}
