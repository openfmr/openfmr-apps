# S2-F: Workflow

**Goal:** a clinic decides the steps of a visit.

**Needs:** S2-0. Builds on `visits/setup.ts`.

- Add, hide, reorder and rename steps; say which role does each and what must be complete before the next; different visit types.
- A visit keeps the workflow it started with, even if the setup changes.
- Skipping a required step needs a reason, which is recorded.

**Check:** a clinic with "nurse, then doctor" and one with a single step both work, and changing the setup doesn't disturb a running visit.

## Decided by the integrator

- Adding a kind of setup: a file in `clinic/internal/setup` that adds itself to `kinds` in `init`, a `Kind` in the list of `clinic/web/src/setup/kinds.ts` with an `Editor` that loads with `later()` of the kit, its name as `setup.name.<name>`, and its schema in `clinic/api/openapi.json`. `useSetup(kind)` gives a screen the setup in use. `EditSetup` does drafts, switching on, conflicts and earlier versions for every kind.
- The check in Go returns what it understood, and only that is kept. Limit every length and every number of things. Refuse what could stop the clinic, and test each refusal.
- What everybody loads first has 100 KB, and 92 are used. Keep yours to about 2 KB, and load the rest with `later()`.
- Browser tests that change a setup go in `clinic/e2e/setup-<lane>.spec.ts`. These run alone, after the others, and each puts the usual setup back.
- Shared files that you may touch, with as few lines as you can: `kinds.ts`, `App.tsx`, `text.ts`, `main.go`, `openapi.json`, `kit.css`. Everything else that belongs to another lane, ask for in your handoff.
- **Owns:** `clinic/internal/visits`, `clinic/web/src/visits`, `clinic/internal/setup/workflow.go`, `clinic/web/src/setup/workflow.ts` and its editor, `clinic/e2e/visits*` and `clinic/e2e/setup-workflow.spec.ts`.
- One kind, `workflow`, saved as `PlanDefinition`: visit types, each with its steps. A step has an id, a name by language, its parts (vital signs, notes, diagnoses), a role from `clinic/web/src/roles.ts`, whether it is required, and which steps must be done before it.
- A visit keeps its workflow: which type, and the version of the setup. Read that version from the engine's history. If it can't be read, say so and use the usual one. A visit without either, such as an old one, uses the usual one.
- The role says who normally does a step. It is shown and not enforced, because roles give no rights until S3-A.
- Skipping a required step needs a reason. It is recorded in the engine with who and when, is shown in the visit, and can't be lost by finishing. The server checks this too, not only the screen.
- S2-D owns the vital signs and own fields (`visit-form`) and will add one line to `Visit.tsx` and `draft.ts`. Leave the vitals part of `visits/setup.ts` as it is.
- The usual workflow is the visit of today, so that existing visits and tests go on working.

## Handoff

- **Works:**
  - Clinic setup → "Steps of a visit": kinds of visit, and for each its steps: add, remove, hide, order (also with the keyboard), name in every language of the app, what is recorded in it, who normally does it, whether it is required, and what must be done first. A table says in words how a visit will go. Four ready-made ones to start from.
  - A visit keeps the kind and the version of the setup that it started with, whatever changes afterwards. Older visits have the usual steps.
  - With more than one kind, people choose when they start a visit.
  - A step begins when those before it are done or skipped. Until then it says what it waits for. "Look again" reads what a colleague did meanwhile.
  - Every step that is required, or that another waits for, can be skipped with a reason. It is kept in the visit with the role, the time and, if the login has one, the name. It shows in the visit, also when it is finished.
  - The server refuses to finish without a required step or a reason, to skip without a reason, and to record something new in a step that must wait.
  - Someone who asks to finish is first shown which steps a colleague skipped meanwhile.
  - If the visit's own steps can't be read (damaged, or not allowed), the visit says so, uses the usual ones, shows everything recorded and skipped, and can be finished.
- **Does not work yet:**
  - Each of vital signs, notes and diagnoses can be in one step of a kind of visit only. A nurse's note and a doctor's note as two steps would need the step to be saved with the note. So a kind of visit has at most three steps that are shown, and a step in which nothing is recorded, such as "explain the medicine", isn't possible.
  - A skip can't be taken back. What is recorded in the step later shows next to it.
  - The practice login has no user name, so only the role and the time say who skipped a step. The engine's audit has the login.
  - If somebody may not read the setup, the server doesn't know what is required either, so they can finish without it.
  - A part that a colleague saves is seen only after "Look again", asking to finish, or opening the visit again.
  - The list of a patient's visits doesn't show the kind. It is in the engine as `Encounter.type`, in one language.
  - The Arabic needs a native speaker. Not tried with a screen reader or on a real phone.
- **Last commit:** see `git log task/S2-F`.
- **Commands run, and results:** `OPENFMR_TEST_PORT=8122 scripts/test.sh` on commit 34dcbda (2026-12-29): go, engine and screens ok, 82 of 82 browser tests, 7 of them in `setup-workflow.spec.ts`. After it only this file changed. 94.8 KB of the 100 KB allowed load at first. Looked at in English at 1100 px and in Arabic at 360 px; the setup page also used with the keyboard, in a test.
- **Decisions, and why:**
  - What a visit started with, and what was skipped, are extensions of the Encounter. They are saved with its version, so finishing can neither miss nor lose a skip.
  - The server chooses the version when a visit starts, not the screen, which can be a minute behind.
  - A step is done when something is recorded in each of its parts. The screen also wants the vital signs that the clinic requires.
  - A step in which something is recorded can still be skipped, because the rest may be impossible to get. Without that, a required vital sign could make a visit impossible to finish. The usual steps can be skipped for the same reason.
  - The words of the editor load with it (`setup/workflowText.ts`), to keep what everybody loads first small.
  - `PlanDefinition.action` describes the steps for other programs. The app doesn't read it.
- **Needed from the integrator:**
  - The server's finish: `complete` in `clinic/internal/visits/workflow.go` ends with the place for `forms.MissingInVisit`. If the step with the vital signs was skipped (`visit.Skipped`, whose `Parts` has "vitals"), required vital signs must not stop the visit.
  - S2-D's own fields go in `Visit.tsx` right after the line with `steps.map`, and what is missing of them in `missing` in `draft.ts`. The vital signs of the clinic go in through `setup.vitals` in `visits/index.tsx`.
  - The README still says that setting up the workflow comes next.
- **Next step:** a review by someone else, then merge. After that, the step on each note and diagnosis, if clinics need the same part twice.
