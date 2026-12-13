# Example: remote site power

An agent helps a duty manager after a storm. Mains power is out at several remote sites, and their batteries are running down. The agent finds the sites at risk and asks to send a generator. agent-gate holds the request until the duty manager approves it in the inbox, then lets the agent's unchanged call through once. Every step goes into the audit log.

The data is synthetic. The sites are invented.

| Tool | Policy | Why |
|---|---|---|
| `list_sites_at_risk`, `get_site_power` | Allow | Reading costs nothing |
| `dispatch_generator(site_id, run_hours)` | Needs approval | A dispatch uses a crew, fuel and one of two generators |
| `disconnect_site_load(site_id)` | Deny | An agent never takes a site off air |

The server calculates battery hours and ranks the sites. The model, when there is one, only chooses and explains.

## Run it

Required tools: the same as `make e2e-gate` (Go, Docker, `kind`, `kubectl`, Helm 4), plus `uv`. Run each command from the repo root.

```sh
make demo          # creates the kind cluster agent-gate-demo, about 3 minutes
```

| What | Where |
|---|---|
| Status page | <http://localhost:8090> |
| Inbox | <http://localhost:8081>. Sign in as `duty.manager@demo.test` with `password` |

In a second terminal:

```sh
make demo-agent    # the agent asks to send a generator, and waits
```

Approve the request in the inbox. The agent carries on within 5 seconds, and the status page shows the generator on its way.

What each screen shows:

- **Status page:** the site that goes dark first, the battery hours of each site on battery against the 8-hour at-risk line, the two generators, and what the agent may do. After a dispatch, the fuel on its way extends that site's bar. The page refreshes every 2 seconds.
- **Inbox:** who asks, for which tool, with which arguments, and the policy's reason. The agent's name comes from the `azp` claim of its token, which the route forwards and `AGENT_GATE_AGENT_NAME_CLAIM` names. It is a label: the approval binds to the caller id. The pending list refreshes every 5 seconds.

The status page also holds the demo controls, so the whole demo runs from the browser:

- **Run the agent** starts the scripted agent. **Try a denied call** makes the call that policy denies. **Reset the storm** puts the sites back to the start and stops a run.
- The terminal beside them shows what the agent prints, line by line. While the agent waits, it links to the request in the inbox. <http://localhost:8090/agent> shows the terminal alone, for a narrow window beside the inbox.
- The agent runs inside the status server, but it signs in to Dex as `power-agent` and makes every call through the gateway, the same as `make demo-agent`.
- **Run with the model** runs the same agent with the Foundry model choosing each call. It needs `make demo-model` first: see below.
- `REMOTE_POWER_DEMO_CONTROLS=1` in `deploy/gate.yaml` turns them on. They have no sign-in, so they are for a local cluster only.

Both screens use the Geist fonts under the SIL Open Font License, in `gate/internal/inbox/static/OFL.txt`.

```sh
make demo-denied   # a call that policy denies
make demo-audit    # verify the audit log, then show that a changed copy fails
make demo-reset    # the sites go back to the start; the audit log stays
make demo-stop     # delete the cluster
```

Sign in as `visitor@demo.test` to see that the approver policy hides the request. A rejection in the inbox stops the agent.

## With a model in Microsoft Foundry

The scripted agent needs no model and no network. With `--foundry`, a model in Microsoft Foundry chooses each call through [Microsoft Agent Framework](https://github.com/microsoft/agent-framework). Sign in with `az login`. No key is stored.

```sh
export FOUNDRY_PROJECT_ENDPOINT=https://<resource>.services.ai.azure.com/api/projects/<project>
export FOUNDRY_MODEL=<deployment>
export FOUNDRY_PRICE_IN=<US$ per million input tokens>    # optional, for the cost line
export FOUNDRY_PRICE_OUT=<US$ per million output tokens>
make demo-agent ARGS=--foundry
```

The run prints its tokens, and its cost when the prices are set. A run uses at most 6 tool calls. A run on `gpt-4.1-mini` used about 2,000 tokens: see the [cost model](../../docs/cost-model.md).

Each run spends money, so `AGENTS.md` asks a coding agent to check with the maintainer first.

### From the status page

The pod has no Azure CLI, so sign it in from your machine. With `az login` done and the `FOUNDRY_*` settings above exported:

```sh
make demo-model    # the page offers Run with the model within a minute
```

It puts the model settings and a Foundry access token in the Secret `foundry`, which the status server reads. No key is stored, and the token expires within about an hour; the page shows the minutes left. Run it again to renew. Each run spends tokens, and the terminal ends with the token count and cost.

## How it works

- `deploy/kind.yaml` publishes fixed ports on `127.0.0.1`, so the demo survives a laptop suspend.
- The issuer is `http://dex.localhost:5556/dex`. A browser sends `*.localhost` to this machine. The gate reaches the same name through a host alias to the Dex service.
- `gated.py` stores a held call and repeats it unchanged every 5 seconds. The approval binds to the exact caller, tool and arguments, so the model is never asked for the call again.
- Each repeat adds an `approval_required` entry to the audit log. `make demo-audit` folds them when it prints.

The design notes are in [the OpenSpec change](../../openspec/changes/remote-power-example/design.md).
