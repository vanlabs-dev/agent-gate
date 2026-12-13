# Proposal

## Why

The inbox pages have no style, because the Content-Security-Policy blocks every stylesheet. They are hard to read on a projector, and the sign-out line shows the opaque `sub` of the approver. A human decides there, so the page must be easy to read.

## What Changes

- Add one inline stylesheet, `gate/internal/inbox/style.css`, embedded in each page.
- Allow it in the Content-Security-Policy by its SHA-256 hash. No other style, no `unsafe-inline`, no script.
- Show the `email` claim of the signed-in human on each page when there is one. Decisions still use the approver id.

## Capabilities

### Modified Capabilities

- `approval-inbox`: the header requirement adds `style-src` with the stylesheet hash, and the pages show the approver's email.

## Impact

- **Changed code:** `gate/internal/inbox/`.
- **Cost:** none.

Approved: 2026-12-13 (vanlabs-dev)
