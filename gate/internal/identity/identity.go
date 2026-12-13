// Package identity maps gateway metadata to the caller and tenant of a call.
package identity

// DefaultCallerClaim is the default metadata key of the caller.
const DefaultCallerClaim = "sub"

// DefaultTenant is the tenant when no tenant claim is configured.
const DefaultTenant = "local"

// Claims names the metadata keys that the gateway forwards. Each key must be
// forwarded by the route, for example `oid: jwt.oid`.
type Claims struct {
	// Caller is the metadata key of the caller. Default "sub".
	Caller string
	// Tenant is the metadata key of the tenant. When empty, StaticTenant is used.
	Tenant string
	// StaticTenant is the tenant when Tenant is empty. Default "local".
	StaticTenant string
	// Name is the metadata key of the caller's display name, for example
	// "azp". It labels requests in the inbox and decides nothing. When empty,
	// requests carry no name.
	Name string
}

// CallerKey is the metadata key of the caller. The inbox reads the ID token
// claim of the same name, so the route must forward the claim under its own
// name, for example `sub: jwt.sub`.
func (c Claims) CallerKey() string {
	if c.Caller == "" {
		return DefaultCallerClaim
	}
	return c.Caller
}

// CallerOf returns the caller value of the claims, or "" when it is missing or
// not a string.
func (c Claims) CallerOf(claims map[string]any) string {
	s, _ := claims[c.CallerKey()].(string)
	return s
}

// NameOf returns the display name of the caller, or "" when Name is not set or
// the claim is missing.
func (c Claims) NameOf(claims map[string]any) string {
	if c.Name == "" {
		return ""
	}
	s, _ := claims[c.Name].(string)
	return s
}

// TenantOf returns the tenant value, or "" when the tenant claim is set and
// missing.
func (c Claims) TenantOf(claims map[string]any) string {
	if c.Tenant != "" {
		s, _ := claims[c.Tenant].(string)
		return s
	}
	if c.StaticTenant == "" {
		return DefaultTenant
	}
	return c.StaticTenant
}
