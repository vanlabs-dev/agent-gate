## MODIFIED Requirements

### Requirement: Responses carry protective headers
Each inbox response SHALL set `Content-Security-Policy` with `default-src 'none'`, `style-src` with only the SHA-256 hash of the inbox stylesheet, `form-action 'self'` and `frame-ancestors 'none'`, and SHALL set `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` and `Cache-Control: no-store`.

#### Scenario: Headers on a page
- **WHEN** a client opens any inbox page
- **THEN** the response has each listed header

#### Scenario: Stylesheet hash
- **WHEN** a client opens an inbox page
- **THEN** the SHA-256 hash of its `<style>` element is the only `style-src` source in the policy, and the policy has no `unsafe-inline`

## ADDED Requirements

### Requirement: Pages name the signed-in human
Each signed-in page SHALL show the `email` claim of the human when the ID token has one, and the approver id otherwise. Decisions SHALL use the approver id only.

#### Scenario: Email claim
- **WHEN** a human whose ID token has an `email` claim opens the pending list
- **THEN** the page shows that email as the signed-in name
