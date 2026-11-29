package approval

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// Notifier hears of each new pending request. Notify runs in the path of the
// call, before the verdict goes back to the gateway, so it must return fast: a
// network notifier queues its work and returns. It returns nothing, so a
// notifier cannot change a verdict.
type Notifier interface {
	Notify(ctx context.Context, r Request)
}

// LogNotifier writes one log line for each new request, with its inbox link.
type LogNotifier struct {
	// InboxURL is the external base URL of the inbox.
	InboxURL string
	// Logger defaults to slog.Default().
	Logger *slog.Logger
}

// Notify implements Notifier.
func (n LogNotifier) Notify(ctx context.Context, r Request) {
	l := n.Logger
	if l == nil {
		l = slog.Default()
	}
	l.InfoContext(ctx, "approval required",
		"ref", r.Ref, "tool", r.Tool, "target", r.Target, "agent", r.Agent,
		"expires_at", r.ExpiresAt.UTC().Format(time.RFC3339),
		"link", strings.TrimRight(n.InboxURL, "/")+"/requests/"+r.Ref)
}

// notify calls the notifier and drops a panic, so that the verdict stands.
func (g *Gate) notify(ctx context.Context, r Request) {
	if g.Notifier == nil {
		return
	}
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "notifier panic", "ref", r.Ref, "panic", p)
		}
	}()
	g.Notifier.Notify(ctx, r)
}
