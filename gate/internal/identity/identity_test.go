package identity

import "testing"

func TestClaims(t *testing.T) {
	m := map[string]any{"sub": "s-1", "oid": "o-1", "tid": "t-1"}
	if got := (Claims{}).CallerOf(m); got != "s-1" {
		t.Errorf("default claim: %q", got)
	}
	if got := (Claims{Caller: "oid"}).CallerOf(m); got != "o-1" {
		t.Errorf("oid claim: %q", got)
	}
	if got := (Claims{}).CallerOf(map[string]any{"oid": "o-1"}); got != "" {
		t.Errorf("missing claim: %q", got)
	}
	if got := (Claims{}).CallerOf(map[string]any{"sub": 7}); got != "" {
		t.Errorf("non-string claim: %q", got)
	}
	if got := (Claims{}).TenantOf(m); got != "local" {
		t.Errorf("default tenant: %q", got)
	}
	if got := (Claims{StaticTenant: "acme"}).TenantOf(m); got != "acme" {
		t.Errorf("static tenant: %q", got)
	}
	if got := (Claims{Tenant: "tid"}).TenantOf(m); got != "t-1" {
		t.Errorf("tenant claim: %q", got)
	}
	if got := (Claims{Tenant: "tid"}).TenantOf(map[string]any{}); got != "" {
		t.Errorf("missing tenant claim: %q", got)
	}
}
