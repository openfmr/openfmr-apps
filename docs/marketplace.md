# The marketplace

People make themes, patient forms, visit forms, visit steps and start pages, and give or sell them to clinics. **It is not online yet.** Everything here runs on your own computer with made-up data, and no money moves.

## Try it

```sh
scripts/market.sh                                              # the marketplace, at http://127.0.0.1:8089
CLINIC_MARKET_URL=http://127.0.0.1:8089 scripts/dev.sh         # in another window: the clinic app
```

Under **Log in** you choose who you are: two people who contribute, one who buys, and one who looks after the marketplace. In the clinic app, open **Clinic setup**, then for example *Name, logo and colours*, and look for **From the marketplace or a file**. `rm bin/market.db*` starts over.

## How it works

1. **Make it** in the clinic app under *Clinic setup*, and press **Save as a file**. The clinic's name, logo and notice are left out. The opening hours can't be shared, because they say who works there.
2. **Send it in** under *Contribute*, with a name, a sentence about it, and a price. 0 gives it away.
3. **Somebody reviews it.** Nothing appears before that, and neither does a new version, a new text or a new price.
4. **A clinic uses it.** It fills the draft on the administrator's screen. They look at it, save it and switch it on, and can go back to an earlier version.

A file holds settings, never programs. The marketplace and then the clinic app check it like everything else that a clinic sets up: colours that nobody can read, steps that could stop the clinic, and parts that they don't know are refused. The clinic sends the marketplace nothing about itself, only which item it wants and the code of a purchase.

## Money

- **OpenFMR is the seller.** Who made it is a contributor, and gets an incentive: 75 % of each sale. The marketplace keeps 25 % (`MARKET_SHARE`), rounded down, so the two are always exactly the price. The fee of the card payment comes out of the marketplace's part.
- The buyer pays on the page of Paygate. We never see a card. What the browser says when it comes back does not count: we ask Paygate, and compare the sale and the amount. Every minute we ask about payments whose buyer did not come back.
- The buyer gets a **code**, which works in the clinic for this item and its later versions.
- A wrong amount, or a second payment for the same thing, waits for a person under *Administration*, and gives nobody anything.
- **Payouts and refunds are made by hand at the bank,** and then written down under *Administration*, because Paygate offers neither. A refund stops the code and takes the incentive back. If it was paid out already, the next sales make up for it.

## Settings

| Setting | |
|---|---|
| `MARKET_PUBLIC_URL`, `MARKET_LISTEN` | Where people open it, and where it listens |
| `MARKET_DATA` | The file with everything. Back it up: it holds who bought what and who is owed what |
| `MARKET_CURRENCY` | In which currency prices are, such as `NPR` |
| `MARKET_SHARE` | How many percent the marketplace keeps. 25 if you don't say. Earlier sales stay as they were |
| `MARKET_PAYGATE_URL` | Paygate's address before `/v1/payments/`. Without it only free things can be had |
| `MARKET_PAYGATE_KEY_FILE` | A file with the key. Or put it in `MARKET_PAYGATE_KEY`. Allow `/pay/return` as the way back there |
| `MARKET_LOGIN_ISSUER`, `_CLIENT`, `_SECRET_FILE`, `_ROLES`, `_SCOPES` | The login server, as for the clinic app. Who has the role `marketplace` reviews and sees every sale |
| `CLINIC_MARKET_URL` | For the clinic app: the marketplace to use. Without it, only files can be opened |
