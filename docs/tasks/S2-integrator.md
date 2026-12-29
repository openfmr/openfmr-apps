# S2: handoff of the integrator

Written on 2026-12-29. The four setup lanes (S2-D forms, S2-E start page, S2-F steps, S2-G look) are merged into `main` and pushed: `origin/main` is 8a1e44e. What came after it is only in the local `main`. That yes was for one push; ask the maintainer before every other one.

## What the maintainer decided

- No attribution to an AI in commits, files or pull requests.
- Each lane is reviewed by someone who did not build it, and merged when it is finished and its full suite passes.
- A nurse's note and a doctor's note are separate steps of a visit.
- Ask before pushing.

## How the lanes meet

- **What a visit requires** is decided in two places that must stay alike: `done`, `lacking`, `place` and `complete` in `clinic/internal/visits/workflow.go`, and `isDone`, `lacking`, `place` and `missing` in `clinic/web/src/visits/draft.ts`. The steps come from the visit's own copy, and the vital signs and questions from the visit form of now.
- **Words that a clinic writes** are `setup.Words` on the server. In a language that is missing, both sides show English if it is there, and else the first one.
- **What everybody loads first** has 96.1 of 100 KB. The visit, the patient form and all editors load later. The next large part must too.
- **Tests at the same time:** the browser tests fall into four parts that don't need each other, each with an engine of its own: `empty` with `files`, `empty` with `stops`, and the `setup*` files in two halves. `scripts/test.sh` still runs them one after the other.

## Open

- **S2 isn't over.** From [the plan](../plan.md): the [summary of a patient](S2-A.md) (A), and the check of the sprint, by a newcomer who completes a visit unaided and someone who can't program who adds a field, a block and a step.
- Not checked by anyone: the Arabic by a native speaker, a screen reader, a real phone, several copies of the server at once.
- The visits of a patient show open ones before all others, because the engine sorts them by their end. The start page sorts for itself; that list could do the same.
- `later()` in the kit announces "Loading…" for each part. With several blocks on a page that is too much.
- The look: edges on the page background are not checked for contrast. `scripts/dev.sh` could set `CLINIC_LOOK_CACHE`.
