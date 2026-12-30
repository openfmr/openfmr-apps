# The public practice version of the marketplace

One pod on a server with k3s, Traefik and cert-manager. **Everything in it is made up, and the payments are imitated.** Don't use this for the real one: it forgets everything.

- **Everybody can contribute** as `contributor`, with the password `contributor-practice`. Many people share this login.
- **Only the administrator accepts something,** with a secret password, so nothing that a visitor writes becomes public by itself. What is offered at first belongs to people as whom nobody can log in.
- **Buying** goes to a page under `/practice-payment` that asks for nothing and moves no money.
- **It forgets everything each night** at 00:25 in Asia/Kathmandu, and whenever it is updated.
- Besides its own version it tests with two older ones that are made up. 0.0.8 knows no text size.
- **It sends no emails.** Contributors see on their page how a test went.
- The pod reaches no other project on the server and not the internet. Of the login server, only the login is public.

## Put it online, or update it

You need what [the demo](../demo/README.md) needs, and a DNS `A` record for the address.

```sh
deploy/market/deploy.sh SSH-NAME WEB-ADDRESS
```

The administrator's password, for the name `administrator`, on the server:

```sh
kubectl -n openfmr-market get secret openfmr-market-login -o go-template='{{.data.administrator | base64decode}}'
```

To use it from a clinic app, start that with `CLINIC_MARKET_URL=https://WEB-ADDRESS`.

Start it again with fresh data: `kubectl -n openfmr-market rollout restart deployment/openfmr-market`

Remove everything: `kubectl delete namespace openfmr-market`
