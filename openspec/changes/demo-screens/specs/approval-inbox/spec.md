## MODIFIED Requirements

### Requirement: The pending list shows what the approver may decide
The pending list SHALL show each pending, unexpired request that the signed-in approver may decide, with its reference, tool, target, caller, arguments on one line, the time since it was made and the time until it expires. The caller SHALL be the request's display name when it has one, and the caller id otherwise. It SHALL NOT show a request whose caller is the approver, or one that the approver policy does not allow. The list SHALL refresh itself every 5 seconds.

#### Scenario: Allowed approver
- **WHEN** an allowed approver opens the pending list while a request is pending
- **THEN** the list shows that request

#### Scenario: Approver not allowed by policy
- **WHEN** an approver that the policy does not allow opens the pending list
- **THEN** the list does not show the request

#### Scenario: Display name
- **WHEN** a pending request has the display name `power-agent`
- **THEN** the list names the caller `power-agent`

### Requirement: A request page shows the full call
A request page SHALL need a session and an allow from the approver policy for the signed-in approver. A viewer that the policy does not allow SHALL get 404, the same as for an unknown reference. The caller of the request SHALL see the page with no forms. A request page SHALL show the reference, tenant, caller id and display name, target, tool, status, policy reason, creation and expiry times, the call digest, each top-level argument as a row, and the full canonical arguments as indented JSON. It SHALL NOT truncate the arguments. It SHALL show the approve and reject forms only while the request is pending and unexpired, and the history of the request after that.

#### Scenario: Pending request
- **WHEN** an allowed approver opens the page of a pending request
- **THEN** the page shows every argument, the policy reason and the approve and reject forms

#### Scenario: Decided request
- **WHEN** an allowed approver opens the page of an approved request
- **THEN** the page shows who approved it and whether the agent has used it

#### Scenario: Viewer not allowed by policy
- **WHEN** a signed-in approver that the policy does not allow opens the page of a pending request
- **THEN** the inbox returns 404 and shows no argument

#### Scenario: Unknown reference
- **WHEN** a client with a session opens the page of an unknown reference
- **THEN** the inbox returns 404

### Requirement: Responses carry protective headers
Each inbox response SHALL set `Content-Security-Policy` with `default-src 'none'`, `style-src` with only the SHA-256 hash of the inbox stylesheet, `font-src 'self'`, `form-action 'self'` and `frame-ancestors 'none'`, and SHALL set `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. Each response SHALL set `Cache-Control: no-store`, except the embedded fonts, which MAY be cached.

#### Scenario: Headers on a page
- **WHEN** a client opens any inbox page
- **THEN** the response has each listed header

#### Scenario: Stylesheet hash
- **WHEN** a client opens an inbox page
- **THEN** the SHA-256 hash of its `<style>` element is the only `style-src` source in the policy, and the policy has no `unsafe-inline`

## ADDED Requirements

### Requirement: The inbox serves its own fonts
The inbox SHALL serve the fonts of its stylesheet from the binary under `/static/`, with no session, and SHALL return 404 for any other file there.

#### Scenario: Font
- **WHEN** a client requests `/static/geist.woff2`
- **THEN** the inbox returns the font as `font/woff2`
