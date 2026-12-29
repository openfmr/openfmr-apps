# S2: handoff of the integrator

Written on 2026-12-29. The four setup lanes (S2-D forms, S2-E start page, S2-F steps, S2-G look) are merged into `main` and pushed up to 8a1e44e. CI failed on that commit, because a page was too wide with the fonts of its computer. The fix, [the summary of a patient](S2-A.md) and the points that were open came after it; `git log origin/main..main` shows what is not pushed. That yes was for one push; ask the maintainer before every other one.

## What the maintainer decided

- No attribution to an AI in commits, files or pull requests.
- Each lane is reviewed by someone who did not build it, and merged when it is finished and its full suite passes.
- A nurse's note and a doctor's note are separate steps of a visit.
- Ask before pushing.

## How the lanes meet

- **What a visit requires** is decided in two places that must stay alike: `done`, `lacking`, `place` and `complete` in `clinic/internal/visits/workflow.go`, and `isDone`, `lacking`, `place` and `missing` in `clinic/web/src/visits/draft.ts`. The steps come from the visit's own copy, and the vital signs and questions from the visit form of now.
- **Words that a clinic writes** are `setup.Words` on the server. In a language that is missing, both sides show English if it is there, and else the first one.
- **What everybody loads first** has 96.2 of 100 KB. The visit, the patient form and all editors load later. The next large part must too.
- **Tests at the same time:** the browser tests fall into four parts that don't need each other, each with an engine of its own: `empty` with `files`, `empty` with `stops`, and the `setup*` files in two halves. `scripts/test.sh` still runs them one after the other.

## Open

- **S2 isn't over.** What is left is [the check with two people](S2-check.md). The maintainer postponed it on 2026-12-29 and let S3 begin; it is not passed. Both cards were rehearsed with a script on a fresh clinic, with the restart in between, and work. That says nothing about whether a person finds the way.
- Not checked by anyone: the Arabic by a native speaker, a screen reader, a real phone.
- **Several copies of the server at once:** tried with two on one engine. When both change or finish the same thing, exactly one wins and the other is told, 25 times out of 25. Two first saves under the same new id are different: 24 times out of 25 both were told "saved" and one text was lost, with one copy just as with two. Ids are random for each row of a screen, so two people can't cause it, only one screen that saves the same row twice at once. The engine can't refuse it yet (see [engine requests](../engine-requests.md)). A login is known only to the copy that made it, because sessions are kept in memory. Until they have a store of their own, whoever runs several copies must send each person always to the same one.
- A clinic whose own colours have edges that are hard to see on the page would now see the usual look, and a message, until it corrects them. A theme folder with such edges is refused at the start. Nobody has either yet.

## Tests in parts

A part needs an engine, an app and a port of its own. `--no-deps` drops the order between the groups, so keep it yourself: `empty` comes before `stops`, and nothing else may run on an engine while `stops` does. That test stops it.
