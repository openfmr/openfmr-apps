# S3-A: Login server and four roles

**Goal:** people log in as themselves, and the engine refuses what their role may not do.

**Owns:** `kit/server/oidc.go` and its tests, `clinic/web/src/Login.tsx`, `clinic/web/src/staff`, `clinic/e2e/login*`, `clinic/e2e/staff*`, `compose.login.yaml`. **Needs:** S3-0. **Test port:** 8162.

- **Login with OpenID Connect,** as a second `Login` beside the practice one: code flow with PKCE, `state` and `nonce`, and a secret that only the server has. Signature, issuer, audience and times of the token are checked. The session gets a new id after the login.
- **Short tokens:** the login server's tokens last 5 to 15 minutes, and a session today ends with its token. Renew it on the server before it ends, once for all requests that wait. If renewing is refused, ask for the login and keep what was typed, as the app already does.
- **Logout** also ends the session at the login server.
- **The role** comes from a claim, whose name is a setting. No role or an unknown one gives the fewest rights. The role never gives a right by itself: the scopes in the token do.
- **Who works here:** an administrator adds and changes people under "Clinic setup": name, what they do, whether they can be booked, and their login. Someone who left is switched off, never deleted, because old records name them.
- **Someone whose login belongs to no person here** can log in, is told so in plain words, and can't record under an empty name.
- **A skipped step names the person**, not only the role. The visit already saves the name if the session has one, so this only needs a test. Who recorded what else is in S3-C.
- **For trying it out,** `compose.login.yaml` starts Keycloak with four made-up people, one for each role. Their passwords are for this only, and the file says so.

**Check:** each of the four logs in at a real Keycloak. For each role and each kind of record, a test asks the *engine* with that person's token, and gets exactly the table in [S3-0](S3-0.md). A token that ended, was signed by somebody else, or is for another program, gets nowhere.

## What the integrator found out

- **The issuer must use `https`, or be on the same computer.** The engine runs in a container, where `127.0.0.1` is the container itself. For the tests, let Keycloak share the engine's network (`network_mode: service:engine`) and use the same port inside and outside, so that `iss` is one address for all three. Not tried yet: begin with this.
- **`user/` scopes reach no patients** until the login server is registered with `-users all`, or each person has a list. Limited people also can't choose ids or create patients, and this app needs both. So register it with `-users all`; a list for each person is a later step.
- **Whoever may only create can't save under a chosen id.** The app saves with `PUT`, so "save" always needs `c` and `u`. Tried on 2026-12-29.
- `App.tsx` decides by the user's *name* whether typed text belongs to the person who logs in again. Two people can have the same name. Use the person's key from S3-0.
- `NewPractice` only works on this computer. Keep it that way, and refuse to start with both logins at once.
- Tokens, codes and `state` never go into a log, also not when the login fails.
- What is not part of this: passwords, second factors and forgotten passwords belong to the login server. Creating logins from our screens waits for the console (S7).
