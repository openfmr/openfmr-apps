# Working on this repo

OpenFMR applications are ready-to-use apps on top of the [OpenFMR engine](https://github.com/openfmr/openfmr), for receptionists, nurses, doctors and patients who need no technical knowledge.

## Rules

1. **The engine only over HTTP**, and only through `kit/fhir`. Never its database, Go code or commands.
2. **Never change the engine's repo.** Write what it lacks in [docs/engine-requests.md](docs/engine-requests.md).
3. **No country in the code:** no national ID formats, currency, language or calendar.
4. **Made-up data only**, and say so in every app.
5. **Tokens stay on the server.** No patient data or tokens in logs, web addresses, browser storage or error messages. Search with POST.
6. **Change a record only with the version that was read,** and keep the parts you don't know. `kit/fhir` does both.
7. **All text goes through `t()`**, in plain words, in every language of the app. Style with `inline` and `block`, never `left` and `right`.
8. **It must look like software for work, not like a generated design.** Tables, toolbars, panels and compact forms from the kit. No decorative cards, big headings, gradients, pills, emoji, coloured side stripes or slogans.
9. **Clinics can change everything they see.** No colours, fonts or sizes outside the theme. Forms, visit steps and dashboards are built from lists of definitions, never written out by hand. A clinic's setup can hide, reorder, rename, add or require; it can't switch off a safety check or hide something already recorded.
10. **Apps use the kit, never each other.** A new dependency needs a reason in the commit.
11. **Ask the maintainer** before you create a repo on GitHub, push, publish or deploy.

## Commands

| | |
|---|---|
| `scripts/dev.sh` | Start the engine and the clinic app at http://127.0.0.1:8091 |
| `scripts/test.sh` | Every check, with a fresh engine and a real Chrome |
| `scripts/market.sh` | Start the marketplace at http://127.0.0.1:8089, with examples and an imitation of the payment service |
| `go test ./...` | Only the Go tests. Run `pnpm build` once before |
| `pnpm --filter ./clinic/web dev` | Screens that reload as you type, at http://127.0.0.1:5173, next to a running `scripts/dev.sh` |

Ports: 8090 engine and 8091 clinic for development; 8089 marketplace and 8087 imitated payments for development; 8092 to 8098 for tests. 8080 and 18080 belong to the engine's own developers, and so do the Docker projects `openfmr` and `openfmr-bench`.

## Who owns which files

| Area | Files |
|---|---|
| Kit | `kit` |
| Clinic: patients | `clinic/internal/patients`, `clinic/web/src/patients`, `clinic/e2e/patients*` |
| Marketplace | `market`, `clinic/internal/market`, `clinic/web/src/setup/FromElsewhere.tsx`, `docs/marketplace.md` |
| Clinic: visits | `clinic/internal/visits`, `clinic/web/src/visits`, `clinic/e2e/visits*` |

Each area has its own `text.ts` for its words and `index.tsx` for its addresses, so a new screen touches no shared file.

**Shared files belong to the integrator:** `kit`, `clinic/api`, `clinic/main.go`, `clinic/web/src/App.tsx` and `text.ts`, `clinic/e2e/help.ts` and `00-start.spec.ts`, `scripts`, `docs/plan.md`, and the package files. Others name the change they need in their task file.

## Working at the same time

1. Take a task from [docs/tasks](docs/tasks/README.md) whose dependencies are done.
2. Claim it: `git worktree add -b task/S1-A ../openfmr-apps-S1-A`. **If the branch exists, someone has it.**
3. Build against `clinic/api/openapi.json`. If it is wrong, ask the integrator; don't differ from it.
4. Give your worktree its own test ports, so that several people can test at the same time: `OPENFMR_TEST_PORT=8102 scripts/test.sh` uses 8102 to 8108. S3-0 has 8152, S3-A 8162, S3-B 8102, S3-C 8112, reviews 8132 and the integrator 8092. Only the integrator runs `scripts/dev.sh`.
   Browser test files run side by side on one engine, so give patients names that no other file uses, and mark a test that stops the engine with `@stops-engine`.
5. Before you stop, fill in **Handoff** in the task file and commit. The next person must be able to go on from that file alone.
6. The integrator reviews and merges, one branch at a time, and runs `scripts/test.sh` after each.

## Before you call a task done

- [ ] `scripts/test.sh` passes, with browser tests for the new journey and for someone without permission.
- [ ] You looked at it in a browser: phone, desktop, right-to-left, keyboard only.
- [ ] The contract, guides and README say only what works, and you ran their commands.
- [ ] Someone who did not write it has reviewed it.
