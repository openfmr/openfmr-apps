# S2-E: Dashboard

**Goal:** after login, people see what their role needs.

**Needs:** S2-0.

- Blocks: find a patient, unfinished visits, today's visits, recently changed patients, numbers for the day, shortcuts, a notice from the clinic. Each shows only what the user's rights allow.
- An administrator arranges blocks for each role; a person can rearrange their own.
- Each block loads by itself, so a slow or failing one doesn't hold up the rest. Lists that may be cut off say so.

**Check:** two roles see different dashboards; one failing block leaves the others working.

## Decided by the integrator

- Adding a kind of setup: a file in `clinic/internal/setup` that adds itself to `kinds` in `init`, a `Kind` in the list of `clinic/web/src/setup/kinds.ts` with an `Editor` that loads with `later()` of the kit, its name as `setup.name.<name>`, and its schema in `clinic/api/openapi.json`. `useSetup(kind)` gives a screen the setup in use. `EditSetup` does drafts, switching on, conflicts and earlier versions for every kind.
- The check in Go returns what it understood, and only that is kept. Limit every length and every number of things. Refuse what could stop the clinic, and test each refusal.
- What everybody loads first has 100 KB, and 92 are used. Keep yours to about 2 KB, and load the rest with `later()`.
- Browser tests that change a setup go in `clinic/e2e/setup-<lane>.spec.ts`. These run alone, after the others, and each puts the usual setup back.
- Shared files that you may touch, with as few lines as you can: `kinds.ts`, `App.tsx`, `text.ts`, `main.go`, `openapi.json`, `kit.css`. Everything else that belongs to another lane, ask for in your handoff.
- **Owns:** `clinic/internal/dashboard`, `clinic/web/src/dashboard`, `clinic/internal/setup/dashboard.go`, `clinic/e2e/setup-dashboard.spec.ts` and `clinic/e2e/dashboard*.spec.ts`.
- One kind, `dashboard`, saved as `Basic`: for each role of `clinic/web/src/roles.ts` a list of blocks, and the notice.
- The dashboard is at `/`. The usual one starts with "find a patient", which is the list that is there today, so that the tests of the other lanes go on working.
- `role` in `/api/session` says what someone sees first. It gives no rights: what someone may not read, the engine refuses, and the block says so or stays away.
- A person's own order is kept in this browser with `recall` and `remember` of the kit, by the ids of blocks only, never anything about patients. A block that the clinic made compulsory, such as the notice, can't be hidden.
- Each block has its own request and its own time limit. Counts come from the engine's totals, and say so if they are not exact.
- "Today" is the day where the browser is, and is sent as two moments with their offset.

## Handoff

- **Works:**
- **Does not work yet:**
- **Last commit:**
- **Commands run, and results:**
- **Decisions, and why:**
- **Needed from the integrator:**
- **Next step:**
