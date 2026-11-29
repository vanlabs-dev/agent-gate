# Verify: approval-inbox

- Date: 2026-11-30
- Command: `bash ~/.claude/skills/greenfield/scripts/verify.sh approval-inbox .`
- Exit: 0, `RESULT: PASS`

## Script output

```text
=== greenfield verify: approval-inbox ===
Project root: /home/van/src/github/vanlabs-dev/agent-gate
Artifact dir: /home/van/src/github/vanlabs-dev/agent-gate/docs/greenfield/approval-inbox

Checking greenfield artifacts...
  OK  01-brainstorm.md
  OK  07-review.md
  note  09-ship.md not present yet

Checking OpenSpec change...
  OK  openspec/changes/approval-inbox

Running project checks (if present)...
go test test/extmcp
ok  	github.com/vanlabs-dev/agent-gate/test/extmcp/cmd/stub-gate	0.007s
ok  	github.com/vanlabs-dev/agent-gate/test/extmcp/cmd/stub-mcp	0.005s
go test gate
ok  	github.com/vanlabs-dev/agent-gate/gate/cmd/agent-gate	0.028s
ok  	github.com/vanlabs-dev/agent-gate/gate/cmd/agent-gate-audit	0.007s
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/approval	0.027s
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/audit	0.004s
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/canonical	0.002s
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/extmcp	0.013s
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/identity	0.001s
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/inbox	0.506s
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/policy	0.015s
?   	github.com/vanlabs-dev/agent-gate/gate/internal/postgres	[no test files]
cd agents/azure-ops && uv run --locked pytest
============================= test session starts ==============================
platform linux -- Python 3.14.10, pytest-9.2.0, pluggy-1.7.0
rootdir: /home/van/src/github/vanlabs-dev/agent-gate/agents/azure-ops
configfile: pyproject.toml
collected 1 item

tests/test_smoke.py .                                                    [100%]

============================== 1 passed in 0.01s ===============================
  OK  make test

RESULT: PASS
```

## Cluster evidence

The script runs `make test` only. `make e2e-gate` ran on a fresh `kind` cluster on 2026-11-30 and exited 0. Its test output:

```text
--- PASS: TestMigrateTwice (0.07s)
--- PASS: TestApproverPolicy (0.11s)
--- PASS: TestPendingAndGet (0.08s)
--- PASS: TestFlow (0.10s)
--- PASS: TestConcurrentReplays (0.13s)
--- PASS: TestConcurrentAppends (0.19s)
--- PASS: TestSessions (0.08s)
ok  	github.com/vanlabs-dev/agent-gate/gate/internal/postgres	0.767s
--- PASS: TestE2E (32.45s)
    --- PASS: TestE2E/Allowed_call (0.01s)
    --- PASS: TestE2E/Denied_call (0.01s)
    --- PASS: TestE2E/Call_that_needs_approval (0.04s)
    --- PASS: TestE2E/Integer_above_2^53 (0.01s)
    --- PASS: TestE2E/Replay_after_approval (0.02s)
    --- PASS: TestE2E/Replay_with_changed_arguments (0.02s)
    --- PASS: TestE2E/Replay_by_another_caller (0.01s)
    --- PASS: TestE2E/Second_replay (0.02s)
    --- PASS: TestE2E/Replay_after_rejection (0.01s)
    --- PASS: TestE2E/Call_with_no_identity_claim (0.00s)
    --- PASS: TestE2E/Inbox_lists_the_request (0.01s)
    --- PASS: TestE2E/Decision_with_no_session (0.01s)
    --- PASS: TestE2E/Decision_with_no_CSRF_token (0.01s)
    --- PASS: TestE2E/Decision_with_a_wrong_CSRF_token (0.05s)
    --- PASS: TestE2E/Approver_not_allowed_by_policy (0.06s)
    --- PASS: TestE2E/Requester_cannot_approve (0.05s)
    --- PASS: TestE2E/Test_route_is_gone (0.01s)
    --- PASS: TestE2E/Sign-out (0.05s)
    --- PASS: TestE2E/Expiry (31.06s)
        --- PASS: TestE2E/Expiry/Replay_after_expiry (0.01s)
        --- PASS: TestE2E/Expiry/Expired_request_refused (0.00s)
    --- PASS: TestE2E/Audit_log (0.50s)
    --- PASS: TestE2E/Phase_1_exit (0.51s)
ok  	github.com/vanlabs-dev/agent-gate/gate/e2e	32.690s
```
