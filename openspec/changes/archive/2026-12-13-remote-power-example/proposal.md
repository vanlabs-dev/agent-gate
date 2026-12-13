# Proposal

## Why

The gate works end to end on `kind`, but its only callers are test programs with `echo` and `delete_thing`. A visitor cannot see what it is for. This change adds a small example that shows the whole loop on one laptop: an agent asks to send a generator to a remote site, a human approves in the inbox, and the audit log proves it. The [brainstorm](../../../docs/greenfield/remote-power-example/01-brainstorm.md) holds scope and success signals.

## What Changes

- Add `examples/remote-power/`, a `uv` project: an MCP server over synthetic site data with a read-only status page, and an agent that is scripted or driven by a model in Microsoft Foundry.
- Add its policy, Dex and gate manifests, and a `kind` config that publishes fixed ports on `127.0.0.1`.
- Add `make demo`, `demo-agent`, `demo-denied`, `demo-audit`, `demo-reset` and `demo-stop`.
- Run the Python lint and tests over both Python projects.

## Capabilities

### New Capabilities

- `remote-power-example`: the example's tools, policy, agent behaviour and make targets.

### Modified Capabilities

None. The gate does not change.

## Impact

- **New code:** `examples/remote-power/`.
- **Changed:** `Makefile`, `.gitignore`, `.github/dependabot.yml`, CI for Python.
- **Docs:** `README.md`, `AGENTS.md`, `docs/conventions.md`, `docs/roadmap.md`, `docs/cost-model.md`.
- **Cost:** the Foundry mode uses pay-per-token model calls in the maintainer's subscription. The scripted mode costs nothing.

Approved: 2026-12-13 (vanlabs-dev)
