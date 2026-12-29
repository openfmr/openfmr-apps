# OpenFMR applications: phases, sprints and handoff

Covers the clinic app from your brief, plus the patient portal, admin console, automation, device connections and openfmr.com. Made-up data only until you decide otherwise.

## Architecture: few parts, each replaceable

- **Every app has the same shape:** React and TypeScript screens, served by one small Go program that holds the login session and calls the engine over HTTP.
- **Why Go for the server part, not Node:** the engine's design 0002 says the console must not need Node to run. One shared server library then covers every app. Node is only used to build the screens.
- **One repo, `openfmr-apps`:** `clinic`, later `portal`, `console`, `automation` and `connect` (devices), and `kit` (shared login, session, FHIR code, translations and screen parts). Apps use only the kit, never each other, so any of them can still move to a repo of its own.
- **What runs:** HTTPS proxy, engine, the apps you choose, a login server (OpenID Connect), and one PostgreSQL. No Redis, Kafka or Kubernetes. Sessions and job queues use their own database and role in that PostgreSQL, never the engine's.
- **Scaling:** engine and apps keep no state, so add copies behind the proxy. Then add a PostgreSQL standby, then split tenants across databases.
- **Speed:** static screens, small bundles, one app request per screen with engine calls made in parallel. S0 sets limits on a slow connection and cheap tablet; CI fails above them.

## Customisable by each clinic, without programming

- **Look:** name, logo, colours, fonts, sizes, corners, spacing and menu position come from a theme folder. Clinics can add CSS of their own. Unreadable colours are refused.
- **Forms:** hide, reorder, rename or require fields, and add fields of their own. Saved as Questionnaire and QuestionnaireResponse.
- **Dashboard:** choose and arrange blocks for each role.
- **Workflow:** the steps of a visit, who does each, and what must be done before the next. Saved as PlanDefinition.
- **Easy setup:** start from a ready-made setup, change it on screen with a preview, try it, then switch it on. Every change can be undone, because the engine keeps old versions.
- **Limits:** a setup can't switch off safety checks, hide what is already recorded, or give anyone more rights.

## Security (confidentiality, integrity, availability)

- **Confidentiality:** the browser gets only a random session id in a secure cookie; tokens stay on the server. Roles are enforced by engine scopes. Patient searches use POST, so names stay out of addresses and logs. The portal is a separate process with separate sessions from staff apps.
- **Integrity:** `If-Match` on every update, saves that are safe to repeat, unfinished visits clearly marked, signed webhooks, engine audit on every request.
- **Availability:** health checks, time limits, clear "engine unreachable" screens, encrypted backups with a restore test every sprint from S4.
- **Every sprint:** threat check of new features, dependency and secret scans, tests for a user without permission. Outside security test before any real patient data.

## Phases and sprints

A sprint ends when its check passes, not on a date. Lanes in a sprint run at the same time.

- **Phase 0, foundation**
  - **S0 (nothing parallel):** repo, `AGENTS.md`, kit skeleton, practice login, session, API contracts between screens and server, CI, browser test against a real engine. *Check: log in and see an empty patient list.*
- **Phase 1, a visit from start to finish**
  - **S1:** A) register, find, edit patients, duplicates. B) visit, vital signs, note, diagnosis. C) website v1: products, docs, honest status.
  - **S2:** A) patient summary. B) edit conflicts, engine down, no permission. C) two countries, one non-Latin script, right-to-left, accessibility. D) setup of forms, dashboard and workflow, and a theme editor. *Check: a newcomer completes a visit unaided, it survives a restart, and someone who can't program adds a field, a dashboard block and a visit step.*
- **Phase 2, a clinic's day**
  - **S3:** A) real login server and four roles. B) schedule and check-in. C) prescriptions and allergy warnings.
  - **S4:** A) orders, results, review. B) printing. C) one-command self-hosting, backup and restore. *Check: each role is refused by the engine, not only hidden on screen.*
- **Phase 3, make it their own, and patient portal**
  - **S5:** A) forms for any purpose, beyond the patient and visit forms of S2. B) tasks, templates, care plans. C) portal: staff invite, login, own summary, visits, prescriptions.
  - **S6:** A) remaining clinic settings and staff messages. B) portal: appointment requests, forms, messages, released results. *Check: patient A can never reach patient B's records, by any route.*
- **Phase 4, admin console and hosting**
  - **S7:** A) console: clinics, staff, roles, patient access, FHIR packages, audit view. B) billing basics. C) guide to building your own app.
  - **S8:** A) hosted sign-up and operations. B) updates, monitoring, load and failover tests. C) website hosting pages. *Check: restore and failover are rehearsed and timed.*
- **Phase 5, automation**
  - **S9:** rules ("when this changes, do that"), signed webhooks to customers' own programs in any language, retries, failed-job list, run history.
  - **S10:** optional hosted running of customer code, isolated, with no network by default and narrow tokens. *Check: hostile code cannot reach another clinic.*
- **Phase 6, device connections**
  - **S11:** a small connector inside the clinic that only calls out over HTTPS and keeps an encrypted queue when offline. HL7v2 results and orders first.
  - **S12:** DICOM: worklists and image links; images stay in an image archive, not the engine. *Check: unplug the network mid-transfer; nothing is lost or doubled, and unmatched results wait for a person.*

## What the engine must provide first

- **Management API:** blocks S7 and hosted sign-up. The console will not fake it.
- **Change notifications:** S9 can start by polling with overlap and removing repeats, but that misses deletions. Production automation waits for the engine.
- **Transactions:** wanted before billing (S7). Until then, ordered saves that can be repeated.
- **Free slots for patients:** the engine hides Schedule and Slot from patient logins, so S6 offers appointment *requests*, not live booking.
- **Holding back unreviewed results:** the engine shows patients all their own records. The portal server filters them until the engine has a rule for this.
- **Updates without stopping:** engine updates need a stop today, so hosting has planned downtime until that changes.
- Each goes in `docs/engine-requests.md` as a generic feature. We never edit the engine repo.

## How several people work at the same time

- **One task, one file, one branch:** `docs/tasks/S1-A2.md` holds goal, files owned, dependencies, contract and check.
- **Claiming:** `git worktree add -b task/S1-A2 ../wt-S1-A2`. If the branch exists, the task is taken. This stops double work without a tool.
- **Contracts first:** when two lanes meet, the contract is merged before either starts. Lanes never share files.
- **Integrator:** one session per sprint owns the kit, contracts, shared files and merges. Others ask it for changes.
- **Handoff, written into the task file before stopping:** what works, what doesn't, last commit, commands run with results, decisions and why, exact next step. A new session must be able to continue from that file alone.
- **Done means:** tests pass against a real engine, checked in the browser, guide updated and its commands run, and reviewed by someone who did not write it.
- **Size:** at most three lanes plus the integrator, so that reviews keep up.

## Decisions

1. **This folder (decided):** all apps are developed here, in `openfmr-apps`, with a folder for each. The website has its own repo, `openfmr/openfmr-com`.
2. **Go for the server part** instead of Node. I suggest yes, for the reasons above.
3. **Login server (decided):** Keycloak for testing and in the guide. It is probably the heaviest part, so S3 measures it; any OpenID Connect provider will work.
4. **Order:** I suggest finishing Phase 2 before the portal, because the portal shows what the clinic app records.
5. **Later:** hosting provider, region and cost before S8. I ask before every GitHub repo, push, publish or deploy.

The state of each sprint is in [tasks](tasks/README.md).
