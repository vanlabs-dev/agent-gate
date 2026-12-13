# Tasks

Work on the branch `feat/remote-power-example`. Run `make check` before each push.

## 1. Example

- [x] 1.1 Write the synthetic fleet, the MCP server and the status page. Verify: unit tests for hours left, ranking, each dispatch refusal, and the status page
- [x] 1.2 Write the gated client and the scripted agent. Verify: unit tests for pass, deny, an unchanged replay until approval, and a new reference after rejection
- [x] 1.3 Write the manifests, the policy and the make targets. Verify: `make demo` from no cluster, a held dispatch, an approval through the inbox sign-in, the dispatch on the status page, a denied disconnect, and `make demo-audit`
- [x] 1.4 Write the Foundry agent. Verify: a run on a real model picks a site, waits for approval, and prints its tokens and cost

## 2. Repo

- [x] 2.1 Add the example to the Python checks, Dependabot and CI. Verify: `make check` passes
- [x] 2.2 Update `README.md`, `AGENTS.md`, `docs/conventions.md`, `docs/roadmap.md` and `docs/cost-model.md`. Verify: each command named in the docs runs
