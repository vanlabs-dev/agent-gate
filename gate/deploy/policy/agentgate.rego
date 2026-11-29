# Policy for the gate end-to-end test on kind.
# The gate evaluates data.agentgate.decision and denies when it is undefined.
package agentgate

decision := {"outcome": "allow", "reason": "echo is allowed"} if input.tool == "echo"

decision := {"outcome": "deny", "reason": "delete_thing on prod is denied"} if {
	input.tool == "delete_thing"
	input.arguments.id == "prod"
}

decision := {"outcome": "approve", "reason": "delete_thing needs approval"} if {
	input.tool == "delete_thing"
	not input.arguments.id == "prod"
}

decision := {"outcome": "deny", "reason": "tool is not allowed"} if {
	not input.tool in {"echo", "delete_thing"}
}

# The gate evaluates data.agentgate.approver for each decision in the inbox and
# refuses it when the result is undefined. The requester rule runs first, in Go.
approvers := {"human@agent-gate.test"}

approver := {"allow": true, "reason": "listed approver"} if {
	input.approver.claims.email in approvers
	input.approver.claims.email_verified == true
}

approver := {"allow": false, "reason": "not a listed approver"} if {
	not input.approver.claims.email in approvers
}

approver := {"allow": false, "reason": "approver email is not verified"} if {
	input.approver.claims.email in approvers
	not input.approver.claims.email_verified == true
}
