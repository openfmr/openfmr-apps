# The public demo

One pod on a server with k3s, Traefik and cert-manager. **Everybody can log in, so it is for made-up people only.**

| Name | Password | |
|---|---|---|
| `reception` | `reception-practice` | Books and checks in |
| `nurse` | `nurse-practice` | Also records allergies, vital signs and notes |
| `doctor` | `doctor-practice` | Also prescribes |

- **It forgets everything each night** at 00:15 in Asia/Kathmandu, and whenever it is updated. Then [the made-up people](people.json) are back, with appointments on that day.
- **The administrator has a secret password,** because an administrator can change the name and look of the clinic for everybody.
- PostgreSQL and the engine listen only inside the pod. The pod reaches no other project on the server and not the internet. Of the login server, only the login is public.
- Nobody can change the shared passwords.

## Put it online, or update it

You need Docker, Go, Node.js, pnpm and Python 3, a DNS `A` record for the address, and an account on the server that may use `kubectl` and, without a password, `sudo k3s`. The certificate names `letsencrypt-prod` as its issuer.

```sh
deploy/demo/deploy.sh SSH-NAME WEB-ADDRESS [MARKETPLACE]
```

The marketplace, such as `https://market.example.org`, is the [practice one](../market/README.md) on the same server, because the pod reaches nothing else. Without it, *Clinic setup* offers only files. Only the administrator can install something.

It takes what is committed. The login server needs about five minutes to start on a busy server.

The administrator's password, on the server:

```sh
kubectl -n openfmr-demo get secret openfmr-demo-login -o go-template='{{.data.administrator | base64decode}}'
```

Start it again with fresh data: `kubectl -n openfmr-demo rollout restart deployment/openfmr-demo`

Remove everything: `kubectl delete namespace openfmr-demo`
