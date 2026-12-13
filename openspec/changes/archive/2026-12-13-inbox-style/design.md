# Design

## Decisions

1. **Inline and hashed, not a file route.** A `/style.css` route would add a path to the inbox and need `style-src 'self'`. An inline `<style>` with a hash allows exactly this stylesheet and nothing else.
2. **Hash computed at start.** `csp` is built from the embedded file, so the hash and the stylesheet cannot drift. A test reads the served `<style>` element and checks its hash against the header.
3. **Email for display only.** The requester rule and the approver policy keep using the approver id from the caller claim.
