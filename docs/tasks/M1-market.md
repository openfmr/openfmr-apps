# M1: Marketplace

**Goal:** people give or sell ready-made parts of a clinic's setup, and an administrator uses them without technical knowledge. How it works is in [the guide](../marketplace.md).

**Owns:** `market`, `clinic/internal/market`, `clinic/web/src/setup/FromElsewhere.tsx`, `docs/marketplace.md`. **Test port:** 8182.

**Decided by the maintainer:** openFMR sells, contributors get an incentive; 25 % stay with the marketplace and 75 % go to the contributor of every sale; eSewa as in kusha-sms, ConnectIPS and cards through Paygate at sajilocharge.com; no codes for buyers, and what is bought installs itself; contributors name from which to which version of OpenFMR it works, and can't send in what fails the test with one of them; a build number that only goes up, and what is new, for every version; only the newest is sold, and who has an older one stays with it or updates; nothing is live before a review.

**Check:** nobody sees what was not reviewed. The shares of every sale add up to its price. A browser that lies about a payment gets nothing. A claim that fails the test can't be sent in. A new version changes nothing in a clinic by itself.

## Handoff

- **Works:** registering, sending in with the version test, reviewing, taking down, eSewa, ConnectIPS and cards against imitations (`market/try/paygate.mjs`), installing by itself, updating or staying, incentives, payouts and refunds as records, and files in the clinic app.
- **Decisions:**
  - A clinic is known by a random key in its `Basic/clinic-marketplace`. Everybody who works there may read that kind of record in the engine, but their tokens stay on our server.
  - A purchase starts at the clinic's server, never by a link: a link from the marketplace only marks the item. What was paid is installed when an administrator's screen loads.
  - The version test runs the real program of each version. It gets no settings and stops after a minute. Tests run in the background, one at a time, and an email says how it went, so that nobody waits for somebody else's test (`tests.go`, `mail.go`).
- **The checks of a setup moved** from `clinic/internal/setup` to `kit/setups`, so that both programs refuse the same.
- **Not tried:** a real mail server, the real eSewa and Paygate, `deploy/shop` on a server, more than a few items.

- **The real one** is in [deploy/shop](../../deploy/shop/README.md): accounts with a confirmed address, kept data, a daily backup, and scripts to fetch and restore it. The practice version stays in `deploy/market`.
  - A contributor's address is the one that the login server confirmed; the marketplace refuses to register anybody without one, except with practice logins.
  - The login server reads `realm.json` only once. `settings.sh` brings later changes of the mail server, the secret and the address.

### Before the real one goes online

See the list in [its README](../../deploy/shop/README.md). Then: ConnectIPS and cards need a payment source at Paygate, with `/pay/return` allowed as the way back.

### Later

- Plugins with code. They need a place to run where they can't reach patients that they shouldn't: S9 and S10 of [the plan](../plan.md).
- Email when something was reviewed or sold. Now people look at their page.
- Other languages than English in the marketplace. Items show in the language of their contributor.
- A clinic is not told about a new version of what it uses.
