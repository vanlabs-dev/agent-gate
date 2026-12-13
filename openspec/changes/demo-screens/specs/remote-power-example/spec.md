## ADDED Requirements

### Requirement: The status page answers which site goes dark first
The status page SHALL lead with the site on battery that goes dark first and the number of sites at risk and free generators. It SHALL show the battery hours of each site on battery on one axis with the at-risk line, and the fuel on its way for a site with a generator sent. It SHALL link to the inbox when `REMOTE_POWER_INBOX_URL` is set.

#### Scenario: Before a dispatch
- **WHEN** the storm starts and no generator is sent
- **THEN** the page says that Saddle Pass (RS-07) goes dark in 2.1 h and that 4 sites are at risk and 2 generators are free

#### Scenario: After a dispatch
- **WHEN** a generator is sent to RS-03 with 12 hours of fuel
- **THEN** the page shows the fuel after the battery of RS-03 and one generator sent to Long Valley
