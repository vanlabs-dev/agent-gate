// Command agent-gate is the gate: an agentgateway ExtMcp server that decides
// each MCP tool call with policy, holds calls that need approval, and writes
// a hash-chained audit log to Postgres.
//
// Each flag also reads an environment variable, named in its help text. The
// flag wins.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"

	"github.com/vanlabs-dev/agent-gate/gate/internal/approval"
	"github.com/vanlabs-dev/agent-gate/gate/internal/extmcp"
	"github.com/vanlabs-dev/agent-gate/gate/internal/identity"
	"github.com/vanlabs-dev/agent-gate/gate/internal/inbox"
	"github.com/vanlabs-dev/agent-gate/gate/internal/policy"
	"github.com/vanlabs-dev/agent-gate/gate/internal/postgres"
)

type config struct {
	GRPCAddr        string
	InboxAddr       string
	InboxURL        string
	PolicyDir       string
	DSN             string
	CallerClaim     string
	AgentNameClaim  string
	TenantClaim     string
	Tenant          string
	Expiry          time.Duration
	LogID           string
	CheckpointEvery int
	OIDCIssuer      string
	OIDCClientID    string
	// OIDCClientSecret comes from AGENT_GATE_OIDC_CLIENT_SECRET only, never a
	// flag, so it is not in the process arguments.
	OIDCClientSecret string
	SessionLifetime  time.Duration
}

// secretEnv holds the OIDC client secret.
const secretEnv = "AGENT_GATE_OIDC_CLIENT_SECRET"

func env(name, def string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return def
}

func parse(args []string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("agent-gate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.GRPCAddr, "grpc-addr", env("AGENT_GATE_GRPC_ADDR", ":9001"), "ExtMcp gRPC listen address (AGENT_GATE_GRPC_ADDR)")
	fs.StringVar(&c.InboxAddr, "inbox-addr", env("AGENT_GATE_INBOX_ADDR", ":8081"), "inbox HTTP listen address (AGENT_GATE_INBOX_ADDR)")
	fs.StringVar(&c.InboxURL, "inbox-url", env("AGENT_GATE_INBOX_URL", ""), "external base URL of the inbox, for the redirect URL and links (AGENT_GATE_INBOX_URL)")
	fs.StringVar(&c.PolicyDir, "policy-dir", env("AGENT_GATE_POLICY_DIR", "/etc/agent-gate/policy"), "directory of .rego files (AGENT_GATE_POLICY_DIR)")
	fs.StringVar(&c.DSN, "dsn", env("AGENT_GATE_DSN", ""), "Postgres connection string (AGENT_GATE_DSN)")
	fs.StringVar(&c.CallerClaim, "caller-claim", env("AGENT_GATE_CALLER_CLAIM", identity.DefaultCallerClaim), "metadata key of the caller and ID token claim of the approver (AGENT_GATE_CALLER_CLAIM)")
	fs.StringVar(&c.AgentNameClaim, "agent-name-claim", env("AGENT_GATE_AGENT_NAME_CLAIM", ""), "metadata key of the caller's display name in the inbox, for example azp; empty shows the caller id (AGENT_GATE_AGENT_NAME_CLAIM)")
	fs.StringVar(&c.TenantClaim, "tenant-claim", env("AGENT_GATE_TENANT_CLAIM", ""), "metadata key of the tenant; empty uses -tenant (AGENT_GATE_TENANT_CLAIM)")
	fs.StringVar(&c.Tenant, "tenant", env("AGENT_GATE_TENANT", identity.DefaultTenant), "fixed tenant when no tenant claim is set (AGENT_GATE_TENANT)")
	expiry := fs.String("expiry", env("AGENT_GATE_EXPIRY", approval.DefaultExpiry.String()), "approval expiry (AGENT_GATE_EXPIRY)")
	fs.StringVar(&c.LogID, "log-id", env("AGENT_GATE_LOG_ID", "local"), "audit log id (AGENT_GATE_LOG_ID)")
	every := fs.String("checkpoint-every", env("AGENT_GATE_CHECKPOINT_EVERY", fmt.Sprint(postgres.DefaultCheckpointEvery)), "entries between checkpoints (AGENT_GATE_CHECKPOINT_EVERY)")
	fs.StringVar(&c.OIDCIssuer, "oidc-issuer", env("AGENT_GATE_OIDC_ISSUER", ""), "OIDC issuer of the inbox sign-in (AGENT_GATE_OIDC_ISSUER)")
	fs.StringVar(&c.OIDCClientID, "oidc-client-id", env("AGENT_GATE_OIDC_CLIENT_ID", ""), "OIDC client id of the inbox; the secret is in "+secretEnv+" (AGENT_GATE_OIDC_CLIENT_ID)")
	lifetime := fs.String("session-lifetime", env("AGENT_GATE_SESSION_LIFETIME", inbox.DefaultLifetime.String()), "inbox session lifetime (AGENT_GATE_SESSION_LIFETIME)")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	c.OIDCClientSecret = os.Getenv(secretEnv)
	var err error
	if c.Expiry, err = time.ParseDuration(*expiry); err != nil || c.Expiry <= 0 {
		return c, fmt.Errorf("invalid -expiry %q", *expiry)
	}
	if c.SessionLifetime, err = time.ParseDuration(*lifetime); err != nil || c.SessionLifetime <= 0 {
		return c, fmt.Errorf("invalid -session-lifetime %q", *lifetime)
	}
	if _, err := fmt.Sscan(*every, &c.CheckpointEvery); err != nil || c.CheckpointEvery <= 0 {
		return c, fmt.Errorf("invalid -checkpoint-every %q", *every)
	}
	if c.DSN == "" {
		return c, errors.New("-dsn is required")
	}
	// A gate that can hold a call but not decide it is not useful.
	var missing []string
	for _, m := range []struct{ name, value string }{
		{"-inbox-url", c.InboxURL}, {"-oidc-issuer", c.OIDCIssuer}, {"-oidc-client-id", c.OIDCClientID}, {secretEnv, c.OIDCClientSecret},
	} {
		if m.value == "" {
			missing = append(missing, m.name)
		}
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("the inbox needs %s", strings.Join(missing, ", "))
	}
	c.InboxURL = strings.TrimRight(c.InboxURL, "/")
	return c, nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		slog.Error("agent-gate", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := parse(args, os.Stderr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	p, err := policy.Load(ctx, cfg.PolicyDir)
	if err != nil {
		return err
	}
	store, err := postgres.Open(ctx, cfg.DSN, cfg.LogID, cfg.CheckpointEvery)
	if err != nil {
		return err
	}
	defer store.Close()
	claims := identity.Claims{Caller: cfg.CallerClaim, Name: cfg.AgentNameClaim, Tenant: cfg.TenantClaim, StaticTenant: cfg.Tenant}
	auth, err := inbox.NewOIDC(ctx, inbox.OIDCConfig{
		Issuer: cfg.OIDCIssuer, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
		RedirectURL: cfg.InboxURL + "/callback", CallerClaim: claims.CallerKey(),
	})
	if err != nil {
		return err
	}
	gate := &approval.Gate{Policy: p, Approvers: p, Store: store, Expiry: cfg.Expiry,
		Notifier: approval.LogNotifier{InboxURL: cfg.InboxURL}}
	in := &inbox.Server{Gate: gate, Sessions: store, Auth: auth, Lifetime: cfg.SessionLifetime}
	slog.Info("agent-gate starts", "policy_version", p.Version(), "inbox_url", cfg.InboxURL)
	return serve(ctx, cfg, gate, claims, in.Handler())
}

// serve runs the gRPC listener and the inbox listener until ctx ends or a
// listener fails.
func serve(ctx context.Context, cfg config, gate *approval.Gate, claims identity.Claims, inboxHandler http.Handler) error {
	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return err
	}
	g := grpc.NewServer()
	extmcp.Register(g, &extmcp.Server{Gate: gate, Claims: claims})
	errc := make(chan error, 2)
	go func() { errc <- g.Serve(lis) }()
	defer g.Stop()

	hl, err := net.Listen("tcp", cfg.InboxAddr)
	if err != nil {
		return err
	}
	h := &http.Server{Handler: inboxHandler, ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 64 << 10}
	go func() { errc <- h.Serve(hl) }()
	defer h.Close()
	select {
	case <-ctx.Done():
		return nil
	case err := <-errc:
		return err
	}
}
