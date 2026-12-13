# Design

## Decisions

1. **The display name is a label, never an identity.** The approval binds to the caller id through the call digest, as before. A name comes from a separate metadata key so a gateway route forwards it on purpose (`azp: jwt.azp`). A call under another name with the same id matches the same request.
2. **The reason is the policy's own text**, stored when the request is made. A later policy change does not rewrite what the approver saw when the agent asked.
3. **Fonts ship in the binary.** The demo runs offline and the CSP stays `default-src 'none'`: only `font-src 'self'` is added. Fonts are public and fixed per build, so they are the one response with a cache header other than `no-store`.
4. **Style: no colour in the chrome.** Ink, one blue for battery data, and red only on what is at risk. Status is a pale pill with the dark ink of its hue. Buttons give press feedback with `scale(.97)` on a strong ease-out curve, off under `prefers-reduced-motion`. Nothing animates on load, because the pages refresh.
5. **The list refreshes, the request page does not.** A new request appears without a click; the page an approver reads holds still.
