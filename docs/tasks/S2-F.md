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
  - Clinic setup → "Steps of a visit": kinds of visit, and for each its steps: add, remove, hide, order (also with the keyboard), name in every language of the app, what is recorded in it, who normally does it, whether it is required, and what must be done first. What was chosen comes back when a step is hidden and shown, or moved and moved back. A table says in words how a visit will go, and what can't be recorded in it. Four ready-made ones to start from.
  - Several steps can have notes or diagnoses, such as a nurse's note and a doctor's note. Each belongs to the step it was written in, also when it is corrected. The vital signs are in one step.
  - A visit keeps its own copy of its steps, whatever changes afterwards, and whoever may read the setup. Older visits have the usual steps.
  - With more than one kind, people choose when they start a visit.
  - A step begins when those before it are done or skipped. "Look again" reads what a colleague did meanwhile.
  - Every step that is required, or that another waits for, can be skipped with a reason. It is kept in the visit with the role, the time and, if the login has one, the name. A reason that is typed and not saved stops the visit from being finished.
  - The server refuses to finish without a required step or a reason, without a vital sign that the visit form requires, and without an answer to a required question of the clinic. The vital signs aren't needed if their step was skipped, or if no step asks for them. A step waits for the required vital signs too. If the clinic hides all vital signs, their step keeps nobody waiting.
  - If the clinic requires more while a visit is open, the server refuses to finish, and the screen then asks for it.
  - If a visit started while the clinic's steps could not be read, or its copy is damaged, it says so, uses the usual ones, shows everything recorded and skipped, and can be finished.
- **Does not work yet:**
  - A step in which nothing is recorded, such as "explain the medicine", isn't possible.
  - A skip can't be taken back. What is recorded in the step later shows next to it.
  - The practice login has no user name, so only the role and the time say who skipped a step. The engine's audit has the login.
  - The list of a patient's visits doesn't show the kind, and shows open visits before all others, because the engine sorts them by their end.
  - The Arabic needs a native speaker. Not tried with a screen reader or on a real phone.
- **Last commit:** see `git log task/S2-F`.
- **Decisions, and why:**
  - What a visit started with, and what was skipped, are extensions of the Encounter. They are saved with its version, so finishing can neither miss nor lose a skip. The step of a note or diagnosis is an extension of its record.
  - The visit has a copy of its steps, not only the version of the setup, so that a required step also counts for somebody who may not read the setup.
  - A record without a known step belongs to the first step that people see with that part. It is never hidden, and counts for one step only. `place` in `workflow.go` and in `draft.ts` must stay the same, and so must `done` and `isDone`.
  - What the visit form requires is that of now, not of the start, because a clinic requires it for a reason.
  - Two steps that people see must have different names in every language, or nobody would know whose note they read.
  - A step in which something is recorded can still be skipped, because the rest may be impossible to get.
  - The visit loads later, because nobody needs it to find a patient. What everybody loads first went from 98.0 to 94.2 KB.
  - `PlanDefinition.action` describes the steps for other programs. The app doesn't read it.
- **Next step:** none here. The step without anything to record waits for a clinic that asks for it.
