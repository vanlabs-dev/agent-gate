# remote-power-example Specification

## Purpose
TBD - created by archiving change remote-power-example. Update Purpose after archive.

## Requirements

### Requirement: Reading site power is allowed
The example policy SHALL allow `list_sites_at_risk` and `get_site_power` with no approval.

#### Scenario: List sites at risk
- **WHEN** the agent calls `list_sites_at_risk`
- **THEN** the call passes and returns the sites on battery with less than 8 hours left, shortest first

### Requirement: A generator dispatch needs the duty manager
The example policy SHALL hold `dispatch_generator` for approval. Only `duty.manager@demo.test` SHALL be allowed to decide it.

#### Scenario: Dispatch before approval
- **WHEN** the agent calls `dispatch_generator`
- **THEN** the gate holds the call with an approval reference and the server records no dispatch

#### Scenario: Approval by the duty manager
- **WHEN** the duty manager approves the request in the inbox
- **THEN** the agent's next identical call passes once and the status page shows the dispatch

#### Scenario: Another user
- **WHEN** `visitor@demo.test` signs in to the inbox
- **THEN** the pending list is empty

### Requirement: The agent replays a held call unchanged
The agent SHALL repeat a held call with the same tool and arguments until it passes. When the gate answers with a new reference, the agent SHALL stop and report the call as refused.

#### Scenario: Rejection
- **WHEN** the duty manager rejects the request
- **THEN** the agent reports that the call was rejected or expired, and no dispatch happens

### Requirement: Disconnecting a site is denied
The example policy SHALL deny `disconnect_site_load`. The server SHALL refuse it as well.

#### Scenario: Denied call
- **WHEN** the agent calls `disconnect_site_load`
- **THEN** the call is refused with the policy reason and no approval reference

### Requirement: The demo runs from one command
`make demo` SHALL create the `kind` cluster `agent-gate-demo`, deploy the example, and print the URL of the status page and the inbox and the sign-in.

#### Scenario: Fresh machine
- **WHEN** `make demo` runs with no cluster present
- **THEN** it exits 0 and `http://localhost:8090` serves the status page

### Requirement: The audit proof is one command
`make demo-audit` SHALL export the audit log, verify it, change one entry in a copy, and show that the copy fails.

#### Scenario: Audit proof
- **WHEN** `make demo-audit` runs after an approved dispatch
- **THEN** the export verifies and the changed copy fails at the changed entry
