package inbox

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/vanlabs-dev/agent-gate/gate/internal/approval"
)

// Authenticator runs the OIDC authorization code flow with PKCE.
type Authenticator interface {
	// AuthURL is the issuer's authorization URL for one sign-in.
	AuthURL(state, nonce, verifier string) string
	// Exchange redeems code with the PKCE verifier, checks the ID token and
	// its nonce, and returns the approver.
	Exchange(ctx context.Context, code, verifier, nonce string) (approval.Approver, error)
}

// OIDCConfig configures the OIDC client. Changing the issuer and client is a
// configuration change only.
type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is the external URL of /callback.
	RedirectURL string
	// CallerClaim is the ID token claim of the approver, the same claim the
	// gateway forwards as the caller.
	CallerClaim string
	// HTTPClient talks to the issuer. Nil is http.DefaultClient.
	HTTPClient *http.Client
}

// OIDC is the Authenticator of one issuer and client.
type OIDC struct {
	cfg      OIDCConfig
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

var _ Authenticator = (*OIDC)(nil)

// NewOIDC reads the issuer's discovery document.
func NewOIDC(ctx context.Context, cfg OIDCConfig) (*OIDC, error) {
	if cfg.CallerClaim == "" {
		return nil, errors.New("inbox: no caller claim")
	}
	p, err := oidc.NewProvider(cfg.context(ctx), cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("inbox: %w", err)
	}
	return &OIDC{
		cfg: cfg,
		oauth: oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, RedirectURL: cfg.RedirectURL,
			Endpoint: p.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: p.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
	}, nil
}

func (c OIDCConfig) context(ctx context.Context) context.Context {
	if c.HTTPClient == nil {
		return ctx
	}
	return oidc.ClientContext(ctx, c.HTTPClient)
}

// AuthURL implements Authenticator. It uses the default response_mode=query,
// so the return to /callback is a GET that carries a SameSite=Lax cookie.
func (o *OIDC) AuthURL(state, nonce, verifier string) string {
	return o.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
}

// Exchange implements Authenticator.
func (o *OIDC) Exchange(ctx context.Context, code, verifier, nonce string) (approval.Approver, error) {
	ctx = o.cfg.context(ctx)
	tok, err := o.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return approval.Approver{}, fmt.Errorf("code exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return approval.Approver{}, errors.New("no ID token in the token response")
	}
	id, err := o.verifier.Verify(ctx, raw)
	if err != nil {
		return approval.Approver{}, fmt.Errorf("ID token: %w", err)
	}
	if id.Nonce != nonce {
		return approval.Approver{}, errors.New("ID token nonce does not match")
	}
	var claims map[string]any
	if err := id.Claims(&claims); err != nil {
		return approval.Approver{}, fmt.Errorf("ID token claims: %w", err)
	}
	caller, _ := claims[o.cfg.CallerClaim].(string)
	if caller == "" {
		return approval.Approver{}, fmt.Errorf("ID token has no %q claim", o.cfg.CallerClaim)
	}
	return approval.Approver{ID: caller, Claims: claims}, nil
}
