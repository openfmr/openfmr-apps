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
  - `/` shows the blocks of the person's role: notice, find a patient, unfinished visits, visits today, recently changed patients, numbers for the day, shortcuts. On a wide screen, what comes after the list of patients stands beside it.
  - Each block that needs data has its own request and time limit (8 seconds on the server, 12 in the browser). One that fails says so and can be tried again. One that the engine refuses says that it is not allowed. A list that is cut off says how many there are. Each says when it was read, and reads again when somebody comes back to the tab after a minute.
  - **Clinic setup → Start page:** the notice, and for each role which blocks, their order, and which nobody may hide, with a preview that has real content.
  - **Arrange this page:** a person's own order and what they hide, for each role in this browser. Only ids of blocks are kept. What the clinic requires later comes back, and what it adds appears.
- **Does not work yet:**
  - The lists have 10 lines and no way to the rest.
  - The 10 are the visits that started last among the 100 that were saved last, because the engine can't sort by the start. With more than 100 unfinished visits, one that was saved long ago can be missing. The count is right.
  - The shortcuts are fixed: new patient, clinic setup, settings. A clinic can't add its own.
  - The notice has one text for all languages and roles.
  - Somebody who may see visits but not patients is refused the lists of visits, because the engine refuses the names.
  - A native speaker has not checked the Arabic.
  - Nobody else has reviewed this yet.
- **Last commit:** the one with this handoff. It changes only this file; the suite ran on the one before it.
- **Commands run, and results:** RESULTS
- **Decisions, and why:**
  - Everybody's page has "find a patient". The server refuses a setup without it and nobody can hide it, because there is no other list of patients.
  - A role that the setup leaves out has the usual blocks. The usual ones are in `clinic/web/src/dashboard/blocks.ts`. The administrator's has only the notice and "find a patient": the tests of all lanes log in as one, and expect nothing else that loads on this page. The first full run failed on that. An administrator can add the numbers on screen.
  - If the setup can't be read just now, a message says so and the usual page is shown under it, so that people can still find patients.
  - The page is still called "Patients", like its place in the menu and as the tests of all lanes expect.
  - "Visits today" started today. Asking the engine for `date=ge…` would also give every older visit that is still open, so the server asks for `sa` the last moment before.
  - The blocks don't read again on a clock, because then the login would never end on a computer that nobody uses.
  - In `kit.css`, one word: the text of a button no longer breaks inside a word.
- **Needed from the integrator:**
  - `EditSetup`: if the clinic's own setup is damaged, choosing exactly the usual one offers no **Switch on**, because it looks the same as what is in use. Somebody must change something first, switch it on, and then go back to the usual one.
  - Kit: `later()` announces "Loading…" with `role="status"`. On a page with several blocks each one does. An option to leave that out would help, and then the administrator's usual page could have the numbers.
  - S2-F: the visits of a patient are also sorted with `_sort=-date`, so open visits come before all others, not in the order in which they started.
  - README, under "What works today": "**Start page:** each role sees its own blocks, such as unfinished visits and the visits of today. Administrators arrange them, and everybody can rearrange their own."
- **Next step:** review. To add a block: its id in `clinic/internal/setup/dashboard.go`, `blocks.ts` and the contract, its words as `dashboard.block.<id>`, and its content in `DataBlock.tsx`.
