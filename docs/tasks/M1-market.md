# M1: Marketplace

**Goal:** people give or sell ready-made parts of a clinic's setup, and an administrator uses them without technical knowledge. How it works is in [the guide](../marketplace.md).

**Owns:** `market`, `clinic/internal/market`, `clinic/web/src/setup/FromElsewhere.tsx`, `docs/marketplace.md`. **Test port:** 8182.

**Decided by the maintainer:** openFMR sells, contributors get an incentive; 25 % stay with the marketplace and 75 % go to the contributor of every sale; card payments through Paygate at sajilocharge.com; nothing is live before a review.

**Check:** nobody sees what was not reviewed. The shares of every sale add up to its price. A browser that lies about a payment gets nothing. What comes from the marketplace changes nothing in a clinic before it is switched on.

## Handoff

- **Works:** registering, sending in, reviewing, taking down, free and paid items, purchases against an imitation of Paygate (`market/try/paygate.mjs`), codes, incentives, payouts and refunds as records, and the panel and files in the clinic app.
- **The checks of a setup moved** from `clinic/internal/setup` to `kit/setups`, so that both programs refuse the same.
- **Not tried:** the real Paygate, a real login server, more than a few items.

### Before it goes online

1. The maintainer creates the payment source at Paygate, and one small real payment is tried and sent back.
2. A login server where people can make an account, with a checked email address, and the role `marketplace` for the reviewers.
3. A backup of `MARKET_DATA` every day, copied to another computer, and one restore tried.
4. A limit for each address on `/api/market/items/{id}/take` and on logins, at the proxy.
5. Terms for buyers and contributors, with how long somebody can ask for their money back. Who agreed and when is kept, but not to which text.

### Later

- Plugins with code. They need a place to run where they can't reach patients that they shouldn't: S9 and S10 of [the plan](../plan.md).
- Email when something was reviewed or sold. Now people look at their page.
- Other languages than English in the marketplace. Items show in the language of their contributor.
- A clinic is not told about a new version of what it uses.
