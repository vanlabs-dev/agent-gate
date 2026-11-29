package inbox

import (
	"context"
	"strings"
	"testing"
)

func TestOIDCSignIn(t *testing.T) {
	is := newTestIssuer(t)
	o := is.client(t)
	ctx := context.Background()
	exchange := func(nonce string) error {
		verifier := randomToken()
		code, _ := is.authorize(t, o.AuthURL("st", "n1", verifier))
		_, err := o.Exchange(ctx, code, verifier, nonce)
		return err
	}

	verifier := randomToken()
	code, state := is.authorize(t, o.AuthURL("st", "n1", verifier))
	if state != "st" {
		t.Fatalf("state %q", state)
	}
	a, err := o.Exchange(ctx, code, verifier, "n1")
	if err != nil || a.ID != "u-human" || a.Claims["email"] != "human@agent-gate.test" {
		t.Fatalf("good sign-in: %+v %v", a, err)
	}

	if err := exchange("other"); err == nil || !strings.Contains(err.Error(), "nonce") {
		t.Fatalf("wrong nonce: %v", err)
	}

	code, _ = is.authorize(t, o.AuthURL("st", "n1", randomToken()))
	if _, err := o.Exchange(ctx, code, randomToken(), "n1"); err == nil {
		t.Fatal("wrong PKCE verifier accepted")
	}

	is.tamper = func(c map[string]any) { c["aud"] = "another-client" }
	if err := exchange("n1"); err == nil || !strings.Contains(err.Error(), "audience") {
		t.Fatalf("ID token for another client: %v", err)
	}

	is.tamper = func(c map[string]any) { delete(c, "sub") }
	if err := exchange("n1"); err == nil || !strings.Contains(err.Error(), `"sub"`) {
		t.Fatalf("missing caller claim: %v", err)
	}
}
