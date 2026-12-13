# Policy of the remote power example.
# The gate evaluates data.agentgate.decision and denies when it is undefined.
package agentgate

read_tools := {"list_sites_at_risk", "get_site_power"}

decision := {"outcome": "allow", "reason": "reading site power is allowed"} if input.tool in read_tools

# A dispatch costs a crew, fuel and one of few generators.
decision := {"outcome": "approve", "reason": "a generator dispatch needs the duty manager"} if {
	input.tool == "dispatch_generator"
}

# No agent takes a site off air. A person does that, outside this system.
decision := {"outcome": "deny", "reason": "an agent may not disconnect a site"} if {
	input.tool == "disconnect_site_load"
}

decision := {"outcome": "deny", "reason": "tool is not allowed"} if {
	not input.tool in (read_tools | {"dispatch_generator", "disconnect_site_load"})
}

# The requester rule runs first, in Go: a caller never approves its own call.
approvers := {"duty.manager@demo.test"}

approver := {"allow": true, "reason": "duty manager"} if {
	input.approver.claims.email in approvers
	input.approver.claims.email_verified == true
}

approver := {"allow": false, "reason": "not the duty manager"} if {
	not input.approver.claims.email in approvers
}

approver := {"allow": false, "reason": "approver email is not verified"} if {
	input.approver.claims.email in approvers
	not input.approver.claims.email_verified == true
}
