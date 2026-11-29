# Ship: approval-inbox

- Date: 2026-11-30
- Pull request: #16. Every check passed on 2026-11-30. Merge and the tag `v0.1.0` are open (task 7.2).
- Verify: PASS, in [08-verify.md](08-verify.md). `make e2e-gate` exited 0 on a fresh `kind` cluster.

## What shipped

- The web inbox, `gate/internal/inbox/`: OIDC code flow with PKCE, sessions in Postgres (migration `0002`), CSRF tokens, the pending list, request pages with the full arguments, approve and reject forms, and protective headers. No JavaScript.
- The approver policy `data.agentgate.approver`, evaluated inside the decision transaction after the requester rule. Each decision entry holds the policy version.
- A `Notifier` interface and `LogNotifier`, called once per new pending request.
- Removed: the test approval endpoint, the bearer verifier, and the flags `-test-endpoints`, `-oidc-audiences`, `-http-addr`.
- `make e2e-gate`: 22 scenarios, with sign-in through Dex and decisions in the inbox, and the `Phase 1 exit` subtest.

## Where things live

| What | Where |
|---|---|
| Specs | `openspec/specs/approval-inbox/`, `openspec/specs/tool-call-approval/` |
| Archived change | `openspec/changes/archive/2026-11-30-approval-inbox/` |
| Code and manifests | `gate/` |
| Risk check of task 1.1 | Passed on a scratch `kind` cluster, since deleted. The checks are in task 1.1 of the archived `tasks.md` |

## Open tasks

- 7.2: after merge, tag `v0.1.0` on the merge commit and push the tag.

## Follow-ups

- Phase 2: set the caller claim to `oid`, map Entra app roles to the approver input, put TLS in front of the inbox, and consider a shorter session lifetime.
- Phase 3: unauthenticated `GET /login` rows have no rate limit once the inbox is public.
- After sign-in the human lands on the list, not the linked request.
