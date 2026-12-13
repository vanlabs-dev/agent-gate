# Brainstorm: remote-power-example

- Date: 2026-12-13
- Change: an example outside the roadmap phases. Phase 2 stays next. The maintainer approved doing it now, and running the four steps in one session.

## Goal

A demo of the whole gate that a visitor can watch in five minutes on one laptop. An agent proposes a real-looking action, a human approves it in the inbox, the action happens, and the audit log proves it.

## Success signals

1. `make demo` builds a `kind` cluster from nothing and prints the URLs.
2. The agent reads freely, its generator dispatch is held, and the dispatch happens only after a human approves in a browser.
3. A call that policy denies never reaches the server.
4. `make demo-audit` verifies the log, then fails on a copy with one changed entry.
5. The same flow runs with a model in Microsoft Foundry choosing the calls, and prints its token cost.
6. With no network, the scripted agent still runs.

## Constraints

- Synthetic data, labelled as such on every screen.
- No change to the gate for this example. It uses the gate as a user would.
- The browser needs no flags and no hosts file entry.
- The model never computes the numbers it decides on. Code does.

## Non-goals

- The anchor agent of [ADR 0004](../../adr/0004-anchor-agent-azure-ops.md). That stays the Azure ops agent of Phase 3.
- Hosting the example on Azure.

## Options considered

1. Reuse the stub MCP server of the end-to-end test. Cheap, but `echo` and `delete_thing` show nothing a visitor cares about.
2. A small MCP server with an operational scenario: remote sites on battery after a storm, and a generator dispatch that needs a person. Chosen.

## Chosen direction

Option 2, under `examples/remote-power/`, in Python. The agent stores a held call and replays it unchanged, as [options.md](../../architecture/options.md) requires.

## Open questions

None.
