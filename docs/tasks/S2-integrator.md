# S2: handoff of the integrator

Written on 2026-12-29. Start here, then read the Handoff in the file of each task. Check everything against `git log`, because the lanes went on for a moment after this was written.

## Where things are

- **`main` (local):** S1-A fixes, S2-0 and the shared parts for the lanes. The full suite passed on it (74 browser tests, d14ddb1). **Nothing is pushed.** `origin/main` is still 5781ee3. Ask the maintainer before every push.
- **Lanes**, each in its worktree `../openfmr-apps-S2-<letter>` on `task/S2-<letter>`, none merged:

| Lane | State when this was written | Next |
|---|---|---|
| S2-G | Built, reviewed: merge after fixes. The fixes below were being made | Check them, full suite, merge first |
| S2-D | Built, full suite passed (83). Review was under way: `S2-D-review.md`, if it is there | Fix what the review found, then merge |
| S2-F | Built, reviewed: merge after fixes. The fixes and the separate note steps were being made | Finish, review again, merge after S2-D |
| S2-E | Being built, no report yet | Finish, review, merge |

## What the maintainer decided

- No attribution to an AI in commits, files or pull requests.
- Each lane is reviewed by someone who did not build it, and merged when it is finished and its full suite passes.
- **A nurse's note and a doctor's note are separate steps** of a visit. It goes into S2-F before the merge.
- Ask before pushing.

## How to merge a lane

1. Its review is done and what had to be fixed is fixed, each with a test.
2. `git merge main` in the lane, resolve, run the full suite there, then merge it into `main` with `--no-ff`. One lane at a time. Then the other lanes take in `main`.
3. Update the board and README.md, which still says that the setup of forms and steps comes next.

Conflicts to expect in all of them: `openapi.json`, `kinds.ts`, `text.ts`, `App.tsx`. S2-D and S2-E also meet in `main.go`, `patients/index.tsx` and `kit.css`. S2-D and S2-F meet in `Visit.tsx` and `draft.ts`, which needs care, see below. First load may be 100 KB; each lane adds about 1 to 3 KB to the 92 of `main`, so measure after every merge.

## Joining S2-D and S2-F

- Server: in `complete` in `clinic/internal/visits/workflow.go`, call `forms.MissingInVisit`. After an error, don't finish. If the step with the vital signs was skipped, ignore `Vitals`. Waiting for a step needs the same idea of "done".
- Screen: keep S2-D's `WithVisitForm`, `useSyncExternalStore(own.subscribe, own.snapshot)`, `own.saveAll()` after `draft.saveAll()`, `<AnswersInVisit>` right after the steps, and in `draft.ts` `answersOf(this.id).missing` and `hasUnsavedAnswers`. `missing` can hold a clinic's own words, so show it with `useWords()`. Leave out required vital signs if their step was skipped.
- Until then the server doesn't refuse to finish a visit that lacks something that the form requires.

## Review of S2-F: to fix before merging

1. A visit started while the setup can't be read (403 or damaged) doesn't say so later (`choose` in `workflow.go`).
2. A typed reason for a skip is lost when the visit is finished (`steps.tsx`, `Visit.tsx`).
3. In the editor, moving a step up and down, or hiding and showing it, drops "what must be done first" and "required" (`settle` in `WorkflowSetup.tsx`).
4. A kept version that isn't a number makes the visit impossible to open (`ErrBadAddress`).
5. Stored on the Encounter: times as `valueDateTime`, the workflow as `valueReference` to the version, names with their language, and a copy of the steps that the server needs, so that nobody who can't read the setup gets past a required step.
6. After a lost answer, one's own skip is reported as a colleague's (`draft.ts`).
7. "Add a step" when nothing is left for it, and a kind of visit that can't record something: say so.

Separate note steps: notes and diagnoses may be in several steps, vital signs in one. Each record keeps the id of its step, also when corrected. Done, waiting, required, skipped and missing are decided for each step by its own records, alike on the server and the screen. A record without a known step id is never hidden and belongs to the first step with that part. "Nurse, then doctor" with a note for each is a ready-made setup.

## Review of S2-G: to fix before merging

- **A1** The length of `font` isn't limited on the server. **A2** The editor is 23 px too wide at 360 px with text size 150, roomy and corner 24.
- Asked for as well: **A3** a slow read puts the old look back after a switch-on; **A4** a font of signs makes the way to the editor unreadable; **A5** limit what `/api/look/check` takes; **A6** a name of invisible characters; **B1** a Go test that logos don't leak into the lists; **B2** `reload()` after a conflict.
- Left open: edges on the page background are not checked for contrast (A7). `scripts/dev.sh` could set `CLINIC_LOOK_CACHE`.

## Not checked by anyone yet

The Arabic by a native speaker, a screen reader, a real phone, several copies of the server at once, and a newcomer doing the check of the sprint in [the plan](../plan.md).
