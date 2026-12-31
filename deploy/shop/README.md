# The real marketplace

**It has not been put online yet.** These files are ready for it. The public [practice version](../market/README.md) stays beside it, at another address.

- **People make their own account,** with an email address that they confirm before they choose a password. A forgotten password is replaced with a link in an email.
- **The administrator** gets the first account, and needs an app on a phone besides the password.
- **Clinics pay with eSewa.** ConnectIPS and cards come when there is a key for Paygate.
- **Everything is kept:** the disks stay even if somebody deletes the whole project.
- **Nothing here reaches another project on the server.** It reaches eSewa, the mail server and its own login. Of the login server, only the login is public.

## Before the first real sale

1. A DNS `A` record for the address, and a mail server that may send for the sender's address.
2. Terms for buyers and contributors, with how long somebody can ask for their money back. The marketplace keeps who agreed and when, but not to which text.
3. A security scan, and a review by somebody who did not write it.
4. One small real purchase with eSewa, and its refund.
5. One restore tried on this server, before there is something to lose.

## Put it online, or update it

You need what [the demo](../demo/README.md) needs. Store the secrets yourself, in your own terminal. What you type for a key or password isn't shown.

```sh
deploy/shop/secrets.sh SSH-NAME esewa
deploy/shop/secrets.sh SSH-NAME mail
deploy/shop/deploy.sh SSH-NAME WEB-ADDRESS NPR
```

Each update saves the accounts first. Run `secrets.sh` and `deploy.sh` again to change a key or the mail server.

The administrator logs in with the email address that you gave under `mail`, and this password. The first login asks for the phone:

```sh
kubectl -n openfmr-shop get secret openfmr-shop-login -o go-template='{{.data.administrator | base64decode}}'
```

When a new OpenFMR is published, put the clinic programs of the earlier versions, built for Linux, into a folder and add `SHOP_RELEASES=FOLDER` before `deploy.sh`.

## Backups

The marketplace writes a copy of its file each day, and at 01:40 in Asia/Kathmandu the accounts are copied too. 14 days are kept on the server. **That doesn't help if the server is lost,** so another computer must fetch them every day:

```sh
deploy/shop/fetch-backup.sh SSH-NAME FOLDER       # fails if the latest one is older than yesterday's
deploy/shop/restore.sh SSH-NAME FOLDER 2030-01-31 # puts one back, after asking
```

A restore loses what was bought since. The money for it is in the list at eSewa.
