# Design

## Context

See [proposal.md](proposal.md). The gate end-to-end test already deploys agentgateway, Dex, Postgres and the gate on `kind`. The example reuses those manifests with its own namespace, issuer, backend and policy.

## Decisions

1. **Fixed ports, not port-forwards.** `deploy/kind.yaml` maps node ports to `127.0.0.1`: gateway 8080, inbox 8081, status page 8090, Dex 5556. A port-forward dies when the laptop sleeps. A port mapping does not.
2. **`dex.localhost` as the issuer.** Browsers send `*.localhost` to the machine itself, so the sign-in needs no flags and no hosts entry. Inside the cluster, the gate reaches the same name through a host alias to a fixed cluster IP of the Dex service.
3. **Inbox at `http://localhost:8081`.** The session cookie is `Secure` with the `__Host-` prefix. Browsers accept it over HTTP only on `localhost`.
4. **Replay in code.** `gated.py` stores a held call and repeats it every 5 seconds until it passes. A new reference means the first request was rejected or expired, and the agent stops. The model never produces the call twice, so the digest always matches. Each repeat appends an `approval_required` audit entry. `audit.sh` folds repeats when it prints.
5. **No free-text arguments.** `dispatch_generator` takes a site id and one of three run lengths. Free text would make each model call differ, and an approval binds to the exact arguments.
6. **Code computes the numbers.** The server calculates battery hours and ranks sites. The model chooses among them and explains.
7. **Deny in two places.** Policy denies `disconnect_site_load`, and the server refuses it as well.
8. **Foundry through Microsoft Agent Framework.** `FoundryChatClient` with `AzureCliCredential`: no key on disk. The MCP tools become function tools whose calls go through `gated.py`. `max_function_calls` limits each run.

9. **`gpt-4.1-mini`, Global Standard.** The trial subscription had no regional Standard quota for a chat model in Australia East on 2026-12-13. The deployment name is configuration, so a regional or Data Zone deployment needs no code change.
10. **The model acts, the gate asks.** The instructions tell the model not to ask the user to confirm. A first run on the real model stopped to ask, which duplicates the gate.

## Risks

- The 30-minute expiry is longer than a real deployment would choose. It keeps a request open during a live walkthrough.
- A rejection leaves one new pending request: the agent's last repeat opens it before the agent stops. It expires on its own.
- The approver is a Dex user with a known password. The cluster listens on `127.0.0.1` only.
