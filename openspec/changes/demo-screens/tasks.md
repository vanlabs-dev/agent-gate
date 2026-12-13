# Tasks

- [x] 1.1 Store the display name and the policy reason with a held request. Verify: approval and identity tests pass, `go vet -tags pgtest` passes
- [x] 1.2 Redesign the inbox pages and serve the fonts. Verify: inbox tests for labels, history, fonts and headers pass
- [x] 1.3 Redesign the status page. Verify: the example's tests pass
- [x] 1.4 Check both screens at 1440, 768 and 390 px. Verify: the design inspector reports no failure and no warning
- [x] 1.5 Run the demo on `kind`. Verify: `make demo`, an approval through Dex, `make demo-denied` and `make demo-audit` pass
