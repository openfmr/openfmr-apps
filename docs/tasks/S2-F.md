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
- **Does not work yet:**
- **Last commit:**
- **Commands run, and results:**
- **Decisions, and why:**
- **Needed from the integrator:**
- **Next step:**
