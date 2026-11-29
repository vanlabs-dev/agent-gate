# Review: approval-inbox

- Date: 2026-11-30
- Session 3, outside voice. Input: the brainstorm, the OpenSpec change `approval-inbox`, the specs `tool-call-approval` and `audit-log`, and the code in `gate/internal/approval`, `gate/internal/identity`, `gate/internal/postgres`, `gate/cmd/agent-gate` and `gate/deploy/`. No prior chat.

## Critical

| # | Finding | Proposed fix |
|---|---|---|
| C1 | `SameSite=Strict` breaks sign-in in a real browser. The issuer redirects back to `/callback` across sites (Entra in Phase 2), so the browser does not send the pre-sign-in cookie and every callback returns 400. The 303 from `/callback` to `/` is in the same cross-site chain, so the new session cookie is not sent either and the human loops to `/login`. On `kind` Dex and the gate share the site `cluster.local`, and the test jar ignores `SameSite`, so `make e2e-gate` passes while Phase 2 fails. | Set `SameSite=Lax` on the session cookie. Keep the CSRF token on every POST and keep `GET` free of side effects. Use the default `response_mode=query`. A unit test asserts the cookie attributes. Edit the brainstorm constraint and the spec. |
| C2 | Only the pending list is filtered. Any identity that can sign in at the issuer (Phase 3: every guest) can open `/requests/<ref>` and read the full arguments of any request, if it knows the ref. The notifier writes the ref into a log line. | The request page needs an allow from the approver policy, the same as the list. A viewer the policy does not allow gets 404, the same as an unknown ref. The requester sees the page with no forms. Add a scenario. |

## Medium

| # | Finding | Proposed fix |
|---|---|---|
| M1 | The caller config names a gateway metadata key (gate-core M4). The inbox reads an ID token claim of the same name. They match only while the route forwards the claim under its own name (`sub: jwt.sub`). Entra `sub` is pairwise per application, so the inbox client and the API see different `sub` values for one human, and the requester rule never matches. | State in the design that the metadata key must equal the claim name. Add a Phase 2 note: set the caller claim to `oid`. |
| M2 | A decision now depends on policy, but its audit entry has `policy_version: null` and no policy reason. The log cannot show which policy let an approver decide. | Set `policy_version` on `approved`, `rejected` and `decision_refused` entries, and the approver policy reason in `reason` on a policy refusal. No schema change: both fields exist. |
| M3 | Each `GET /login` with no cookie inserts a row, with no sign-in needed. Expired rows go only at sign-in. Anyone who reaches the listener can grow `inbox_sessions` without limit. | Delete expired rows at each `/login` as well as at sign-in. Record the open risk for Phase 3, when the inbox is public. |
| M4 | Approver claims are fixed at sign-in for up to 8 hours. An approver removed at the issuer keeps deciding until the session ends. | Add a risk line. Phase 2 can shorten the lifetime. No code change. |
| M5 | `Notify` runs in the `Gate.Check` path, before the verdict returns to the gateway. A slow notifier (Teams in Phase 5) delays the call toward the gateway deadline. | State in decision 6 that `Notify` must return fast and a network notifier must queue its work. No code change for `LogNotifier`. |

## Minor

| # | Finding | Proposed fix |
|---|---|---|
| N1 | The proposal lists the removed flags but not `-http-addr`, which `-inbox-addr` replaces. | Add `-http-addr` to the BREAKING line. |
| N2 | `POST /logout` redirects to "a signed-out page" that is not in the route table, which says every other path returns 404. | Render the signed-out page in the `POST /logout` response. No new route. |
| N3 | Design decision 7 does not name the client for the password grant. It must be in the `trustedPeers` of `agent-gate` to get the shared audience, and `password` must be in `oauth2.grantTypes`. | Add both to task 1.1 and decision 7. |

## Accepted with no change

- An outsider who knows the ref of an expired or decided request gets 409, not 403, because `CheckDecision` runs before the policy. It shows only the state, and the ref is 128 random bits.
- After sign-in the human lands on the list, not the request the notifier linked. One click more. Fine for Phase 1.
- The test jar sends `Secure` cookies over `http`. The gate always sets `Secure`. Covered by the C1 unit test on attributes.

## Resolution

On 2026-11-30 the maintainer accepted every fix for C1, C2, M1 to M5 and N1 to N3. They are folded into the OpenSpec change with `/opsx:update`: `proposal.md`, the specs `approval-inbox` and `tool-call-approval`, `design.md` and `tasks.md`. The brainstorm constraint on `SameSite` is edited to match. The items under "Accepted with no change" stand as written.
