## ADDED Requirements

### Requirement: A held request carries labels for the approver
When the gate holds a call, it SHALL store the policy's reason and, when the agent name setting names a metadata key, the caller's display name from that key. Neither SHALL take part in the call digest, so a display name never changes which request a call matches.

#### Scenario: Name and reason
- **WHEN** the agent name setting is `azp` and a call with `azp` `power-agent` is held with the reason `a generator dispatch needs the duty manager`
- **THEN** the stored request has that display name and that reason

#### Scenario: Name is a label only
- **WHEN** the same caller id repeats a held call under another display name
- **THEN** the gate returns the same reference
