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

## Handoff

**On `task/S3-A`, which begins at `task/S3-0`.** Review and merge that one first.

- **Works:**
  - `kit/server/oidc.go`: code flow with PKCE, state and nonce, a secret that only the server has, and an ID token whose signature, issuer, audience, times and nonce are checked. `renew.go` gets new tokens before the old ones end, once for all requests that wait.
  - Logging out ends the login at the login server too, by a call from our server.
  - If a login runs out, the next one opens in another tab, and what was typed waits in the first. Another person sees nothing of it.
  - "Who works here": add and change people, link them to a login, switch off who left. Two people can't have the same login.
  - Whoever is linked to nobody is told so, with the code that an administrator needs. Without any name, neither from the login server nor from the list, nobody can record vital signs, notes, diagnoses or answers, or skip a step.
  - `compose.login.yaml` and `login/realm.json`: Keycloak with four people, one for each role. A test compares its scopes with `rights.go`.
- **Checked:** at a real Keycloak 26.8.4, each role gets exactly the table of [S3-0](S3-0.md) from the engine, a changed token and an ID token get `401`, and logging out ends its session. Once also with tokens of 50 seconds, so that every request had to renew. With a login server that lies, in Go: tokens signed by somebody else, for another program, from another server, ended, or from an earlier login.
- **All tests:** the Go checks and all 143 browser tests passed in parts, those of the login three times over. On a computer that was very busy, one test of the setup ran out of time and Keycloak needed more than three minutes; both passed when it was calmer, and `scripts/login.sh` now waits five. `scripts/dev.sh --login` was tried on other ports. `scripts/test.sh` itself was run only with the login tests, not with all of them in one go.
- **Decisions, and why:**
  - **The app always asks for the password** (`prompt=login`). Without it, Keycloak let the next person at the same computer in as the one before. If the one before didn't log out, Keycloak shows their name, and the round arrow beside it is for somebody else.
  - **The ID token never goes into an address.** The usual way to log out would put it there, and it would stay in the browser's history.
  - **The login server is asked for its addresses at the first login**, not at the start, so that the two can start in any order.
  - **Of several roles, the first is** doctor, nurse, staff, administrator, in this order, because Keycloak names them in any order. It decides only the start page.
  - **An administrator links a login by a code** that the person sees after logging in. The app has no way to list the people of a login server.
  - **New dependencies:** `go-oidc`, which the engine uses too, and `oauth2`. Checking signatures is nothing to write ourselves. `go-jose` comes with them, and the tests use it to sign.
- **Keycloak needs** about 560 MB of memory and 26 to 48 seconds to start, on a busy laptop (left over from S0).
- **Not done:**
  - After a login, the start page opens, not the page that somebody wanted to open.
  - A renewal also reads who the person is, so a new link or name counts after 10 minutes at most, or after the next login.
  - Someone who left can still get in until their login is ended at the login server. The screen says so.
  - Not tried: a login server other than Keycloak, one with `https`, and a person with two roles at a real one.
  - The Arabic needs a native speaker. No security scan (HawkScan has no key).
- **Test ports:** the engine's port, then the app, one for a test, Keycloak, and the app that uses it: five in a row.
- **Next step:** a review by someone who did not build it.
