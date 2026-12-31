# The marketplace

People make themes, patient forms, visit forms, visit steps and start pages, and give or sell them to clinics. **Only a practice version is online.** Everything here runs on your own computer with made-up data, and no money moves.

## Try it

```sh
scripts/market.sh                                              # the marketplace, at http://127.0.0.1:8089
CLINIC_MARKET_URL=http://127.0.0.1:8089 scripts/dev.sh         # in another window: the clinic app
```

Under **Log in** you choose who you are: two people who contribute, and one who looks after the marketplace. Buyers need no account. In the clinic app, open **Clinic setup**, then for example *Name, logo and colours*, and look for **From the marketplace or a file**. `rm bin/market.db*` starts over.

With `scripts/market.sh --login`, people make an account instead, as in the real one. The emails appear at http://127.0.0.1:8085, and nothing leaves your computer.

A public practice version, with a login server and imitated payments: [deploy/market](../deploy/market/README.md). The real one, not online yet: [deploy/shop](../deploy/shop/README.md).

## For clinics

1. **Choose** something in the clinic app, or on the marketplace's page, which asks for your clinic's address and takes you there.
2. **Install** what is free, or **Buy and install**: pay with eSewa, ConnectIPS or a card. There is no code to type in.
3. **It installs and switches on by itself**, for everybody in the clinic. Your clinic's name, logo and notice stay. *Earlier versions* brings back what you had.

When a new version comes out, nothing changes by itself. The clinic sees what is new, and stays with its version or updates. Whoever bought it doesn't pay again. Only the newest version can be bought.

If the buyer closes the browser after paying, it is installed the next time an administrator opens that page. If something was changed in the clinic after installing, an update replaces it; *Earlier versions* has it.

## For contributors

Make an account and confirm your email address with the link that you get. Results of tests go there, and so do questions about money. Nobody can contribute with an address that isn't confirmed.

1. **Make it** in the clinic app under *Clinic setup*, and press **Save as a file**. The clinic's name, logo and notice are left out. The opening hours can't be shared, because they say who works there.
2. **Send it in** under *Contribute*: a name, a sentence, the price (0 gives it away), and for every version:
   - **Version**, such as 1.2, which people see, and a **build number** that is higher than every build before, also than one that was refused.
   - **What is new.**
   - **From which to which version of OpenFMR it works.**
   Then you can close the page. The marketplace tests the file with each of these versions, when it is its turn, and writes an email with the result. The page shows it too. If one of the versions can't use it, nobody reviews it until you send in a new build with a corrected file or other versions.
3. **Somebody reviews it.** Nothing appears before that, and neither does a new version, text or price.
4. **When a new OpenFMR comes out**, clinics that have it can't get your app until you add that version under *Contribute*. It counts as soon as the test passed, without a new build or review. If it doesn't pass, nothing changes.

A file holds settings, never programs. The test runs the real clinic program of each version, `clinic check KIND`, which refuses colours that nobody can read, steps that could stop the clinic, and parts that it doesn't know. It can't tell whether a form is a good idea: that is what the review is for.

### How tests make room for others

Tests wait in a line and run one at a time, one version after the other, on one processor. While the computer is busy they don't start (`MARKET_TEST_LOAD`), but after 30 minutes one runs anyway. A test that could not run is tried again later, and the contributor hears nothing of it. They continue after a restart. Under *Administration* you see how many wait.

An email holds only the version, the result and a link, nothing that somebody typed, because the address may be a stranger's. Nobody gets more than 20 in a day. An email that can't be sent is tried again for about a day.

## What the marketplace knows about a clinic

A random key that the clinic's app made up, which items it installed or bought, its version of OpenFMR when it asks, and the address to go back to after paying. No name, no person, no patient. The key is in the clinic's own records in the engine, so it is in the same backup; if it gets lost, the marketplace doesn't know the clinic's purchases any more.

## Money

- **OpenFMR is the seller.** Who made it is a contributor, and gets an incentive: 75 % of each sale. The marketplace keeps 25 % (`MARKET_SHARE`), rounded down, so the two are always exactly the price. Fees of the payment services come out of the marketplace's part.
- **eSewa** is asked directly, as kusha-sms does it. **ConnectIPS and cards** go through Paygate of SajiloCharge. The buyer pays on their pages. We never see a card or password.
- What the browser says when it comes back does not count: we ask the service, and compare the sale and the amount. Every minute we ask about payments whose buyer did not come back.
- A wrong amount, or a second payment for the same thing, waits for a person under *Administration*, and gives nobody anything.
- **Payouts and refunds are made by hand at the bank,** and then written down under *Administration*. After a refund the clinic can't install it again, and the incentive is taken back. If it was paid out already, the next sales make up for it.

## A new version of OpenFMR

Raise `Version` in `kit/release/release.go` when a setup can hold something new, or something is refused that was allowed. Keep the clinic program of every published version in the folder `MARKET_RELEASES`, named by its version, such as `0.1.0`, built for the marketplace's own computer. The marketplace offers and tests exactly these and its own version. For trying it out, `scripts/releases.sh` makes two older ones up.

## Settings

| Setting | |
|---|---|
| `MARKET_PUBLIC_URL`, `MARKET_LISTEN` | Where people open it, and where it listens |
| `MARKET_DATA` | The file with everything. Back it up: it holds which clinic bought what and who is owed what |
| `MARKET_BACKUP` | A folder for a whole copy of that file each day. The last 14 stay. Copy them to another computer |
| `MARKET_RELEASES` | The folder with the clinic program of each earlier version |
| `MARKET_TEST_LOAD` | How busy each processor may be when a test starts, as in `/proc/loadavg`. 1.5 if you don't say. With 0, tests never wait |
| `MARKET_MAIL_SERVER`, `MARKET_MAIL_FROM`, `MARKET_MAIL_USER`, `MARKET_MAIL_PASSWORD_FILE` | The mail server with its port, such as `mail.example.org:587`, the address that emails come from, and its login. Without a server, contributors see results only on their page |
| `MARKET_CURRENCY` | In which currency prices are, such as `NPR` |
| `MARKET_SHARE` | How many percent the marketplace keeps. 25 if you don't say. Earlier sales stay as they were |
| `MARKET_ESEWA_URL`, `MARKET_ESEWA_CODE`, `MARKET_ESEWA_SECRET_FILE` | eSewa: its address before `/main/v2/form`, the product code, and a file with the secret. Without the address, eSewa is not offered |
| `MARKET_PAYGATE_URL`, `MARKET_PAYGATE_KEY_FILE` | Paygate: its address before `/v1/payments/`, and a file with the key. Allow `/pay/return` as the way back there. Without the address, neither ConnectIPS nor cards are offered |
| `MARKET_LOGIN_ISSUER`, `_CLIENT`, `_SECRET_FILE`, `_ROLES`, `_SCOPES` | The login server, as for the clinic app. Who has the role `marketplace` reviews and sees every sale. The ID token must hold `email` and `email_verified` |
| `MARKET_TRIAL` | Any value makes every page say that it is a test version |
| `CLINIC_MARKET_URL` | For the clinic app: the marketplace to use. Without it, only files can be opened |
