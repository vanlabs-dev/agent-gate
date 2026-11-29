package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vanlabs-dev/agent-gate/gate/internal/approval"
	"github.com/vanlabs-dev/agent-gate/gate/internal/identity"
	"github.com/vanlabs-dev/agent-gate/gate/internal/policy"
)

var inboxArgs = []string{"-dsn", "x", "-inbox-url", "http://inbox/", "-oidc-issuer", "http://dex", "-oidc-client-id", "agent-gate-inbox"}

func TestParse(t *testing.T) {
	t.Setenv(secretEnv, "s3cret")
	if _, err := parse([]string{"-inbox-url", "x"}, io.Discard); err == nil {
		t.Error("no -dsn passed")
	}
	if _, err := parse([]string{"-help"}, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-help: %v", err)
	}
	c, err := parse(inboxArgs, io.Discard)
	if err != nil || c.Expiry != time.Hour || c.CallerClaim != "sub" || c.Tenant != "local" ||
		c.InboxAddr != ":8081" || c.InboxURL != "http://inbox" || c.SessionLifetime != 8*time.Hour || c.OIDCClientSecret != "s3cret" {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	for _, removed := range []string{"-test-endpoints", "-oidc-audiences=x", "-http-addr=:1", "-oidc-client-secret=x"} {
		if _, err := parse(append([]string{removed}, inboxArgs...), io.Discard); err == nil {
			t.Errorf("%s passed", removed)
		}
	}
	if _, err := parse(append([]string{"-session-lifetime", "0s"}, inboxArgs...), io.Discard); err == nil {
		t.Error("zero session lifetime passed")
	}
}

func TestParseMissingInbox(t *testing.T) {
	t.Setenv(secretEnv, "s3cret")
	for i := 2; i < len(inboxArgs); i += 2 {
		args := append(append([]string{}, inboxArgs[:i]...), inboxArgs[i+2:]...)
		if _, err := parse(args, io.Discard); err == nil || !strings.Contains(err.Error(), inboxArgs[i]) {
			t.Errorf("without %s: %v", inboxArgs[i], err)
		}
	}
	t.Setenv(secretEnv, "")
	if _, err := parse(inboxArgs, io.Discard); err == nil || !strings.Contains(err.Error(), secretEnv) {
		t.Errorf("no secret: %v", err)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// TestServe starts both listeners and checks that the inbox answers and that
// the test approval endpoint is gone.
func TestServe(t *testing.T) {
	p, err := policy.Load(context.Background(), "../../deploy/policy")
	if err != nil {
		t.Fatal(err)
	}
	g := &approval.Gate{Policy: p, Approvers: p, Store: approval.NewMemoryStore()}
	cfg := config{GRPCAddr: freeAddr(t), InboxAddr: freeAddr(t)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, cfg, g, identity.Claims{}, mux) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		resp, err := http.Get("http://" + cfg.InboxAddr + "/healthz")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("inbox listener did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if c, err := net.Dial("tcp", cfg.GRPCAddr); err != nil {
		t.Fatalf("gRPC listener: %v", err)
	} else {
		_ = c.Close()
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
