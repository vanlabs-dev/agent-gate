# Proposal

## Why

The inbox and the status page of the remote power example are readable but plain. A person who approves an agent's action must see at a glance who asks, for what, and why policy holds it. The inbox shows the caller as an opaque token `sub` (`Cgtwb3dlci1hZ2VudA`) and the arguments only as JSON. The status page is one table, so the question it must answer, which site goes dark first, takes reading.

## What Changes

- The gate stores two labels with each held request: the caller's display name, from a metadata key set by a new `AGENT_GATE_AGENT_NAME_CLAIM` setting (for example `azp`), and the policy's reason. Neither takes part in the call digest. Migration `0003_request_labels.sql` adds the columns.
- The inbox gets a new layout: a top bar with the product and the signed-in human, a pending list that says "power-agent wants to call dispatch_generator" with the arguments on one line, and a request page with the policy reason, the arguments as rows, the decision beside them, a history once decided, and the record below.
- The inbox serves the Geist fonts (SIL Open Font License) from the binary. The Content-Security-Policy adds `font-src 'self'`. The pending list refreshes every 5 seconds.
- The status page of the example leads with the first site to go dark, shows the battery hours of each site on battery on one axis with the at-risk line, the generators and what the agent may do, then all sites. It links to the inbox when `REMOTE_POWER_INBOX_URL` is set.

## Capabilities

### Modified Capabilities

- `approval-inbox`: the list and request page requirements, and the header requirement (`font-src 'self'`).
- `tool-call-approval`: a held request stores a display name and the policy reason.
- `remote-power-example`: the status page answers which site goes dark first.

## Impact

- **Changed code:** `gate/internal/{approval,identity,extmcp,postgres,inbox}`, `gate/cmd/agent-gate`, `examples/remote-power/`.
- **Schema:** one additive migration with defaults. Rows written before it show the caller id.
- **Cost:** none.

Approved: 2026-12-13 (vanlabs-dev)
