# S1-B: Visits

**Goal:** a nurse starts a visit, records vital signs, a note and a diagnosis, and finishes it.

**Owns:** `clinic/internal/visits`, `clinic/web/src/visits`, `clinic/e2e/visits*`. **Needs:** S1-0. Make test patients through the engine, so that you don't wait for S1-A. **Contract:** `/api/visits/*`, `/api/patients/{id}/visits`.

- Records: Encounter, Observation (LOINC codes, UCUM units), Condition. Decide between ClinicalImpression and DocumentReference for the note, and write down why.
- Every part is saved separately and shows whether it is saved. Finishing waits for all of them.
- An unfinished visit is clearly marked wherever it is listed.
- `37.0` stays `37.0`. Impossible values are refused, unusual ones only questioned.

**Check:** a browser test of a whole visit, and one where the engine stops halfway and nothing is lost or doubled.

## Handoff

- **Works:**
  - The visits of a patient, newest first, page by page, with "Not finished" and "Not saved" where they apply, and "Start a visit".
  - The visit screen: vital signs, notes, diagnoses, finish, and a read-only view afterwards. Every row saves itself when the user leaves it, and says whether it is saved.
  - `setup.ts` describes the steps and vital signs: order, hidden, required, own words, units, first unit, what is unusual. Recorded parts always show. The server decides what is impossible, in `clinic/internal/visits/vitals.json`.
  - Lost answers: every save, the start and the finish can be repeated without doubling anything. The screen first repeats exactly what it sent, then saves what was typed since.
  - Two people: the other value is shown, with "Use theirs" and "Use mine". If someone else finished the visit, what was typed stays readable.
  - Decimal commas, digits of every script, `37.0` stays `37.0`, and nothing is converted.
- **Does not work yet:**
  - Nothing can be removed or marked as entered by mistake, neither a part nor a visit, and a finished visit can't be corrected.
  - **Finishing at the same moment as a colleague saves.** The version of the visit does not change when a part is saved. After finishing, the server refuses new parts, and the finished screen shows everything recorded. But a part that was already past that check can still arrive a moment later, and the finishing person sees it only after opening the visit again. They are also not told beforehand that a colleague added something. A transaction that saves the part together with the visit's version would close this.
  - Two first saves of the same part at the same moment can both be written (see `docs/engine-requests.md`).
  - Records from other programs: vital signs with other codes or without a number, and visits that are planned, cancelled or entered by mistake, are not shown.
  - "Required" is only checked on the screen, not by the server.
  - Typed text that is not saved stays in memory while the user opens another page of the app. If they then log out **on a page without visits**, it stays until the browser tab is reloaded, and someone who logs in on the same tab and may open that visit would see it. Logging out on a visit or patient screen removes it.
  - The Arabic needs a native speaker. Not tried with a screen reader or on a real phone.
- **Last commit:** see `git log task/S1-B`.
- **Commands run, and results (2026-12-29):** `OPENFMR_TEST_PORT=8112 scripts/test.sh`: everything passes, with 20 browser tests, 11 of them for visits (two of these check a clinic's setup without a browser). 81.5 KB of the 100 KB allowed. Looked at in English at 1100 px, light and dark, in Arabic at 360 px, and with `CLINIC_THEME=themes/example`.
- **Decisions, and why:**
  - **The note is a ClinicalImpression** (its `summary`): it is what a clinician thinks during a visit, as plain text that can still change. A DocumentReference is for finished files and would hide the text in base64. A signed or printed summary can become one in S4.
  - Every visit gets the class "ambulatory", because the app has no wards.
  - A corrected vital sign keeps the status `final`; the engine's history has the older value.
  - Changing the words of a diagnosis removes a code that another program gave it, because the code described the old words.
  - Limits belong to a unit, not to a vital sign, because 98.6 is right in °F and impossible in °C. "Unusual" is wide enough for newborns. A clinician should check these numbers.
  - Finishing asks once more, because it can't be undone here.
  - A part of another visit or patient answers "not found"; a finished visit answers `409`.
- **Needed from the integrator:**
  - Contract: `GET /api/patients/{id}/visits` takes `?cursor=`, which is missing there. The cursor holds a visit's id and date in base64. Remove `x-planned` from the visits addresses.
  - Kit: a way to hear that someone logged out or another person logged in. Then `dropDrafts()` in `visits/draft.ts` can run on every page.
  - `patients`: share the function that chooses a name; `visits.go` has a copy.
  - `clinic/e2e/tsconfig.json`: `"jsx": "react-jsx"`, so that tests can import screen code with its types.
  - `kit/fhir`: transactions, for the race above.
  - Kit: `dl.facts` in two columns on a phone; one column pushes the vital signs down.
  - Layout classes in `visits.css`: a line with text and buttons, a value with its unit, and text that keeps its line breaks. Move them to the kit if S1-A needs them too.
- **Next step:** a review by someone else, then merge. After that, S2-F can store a clinic's own setup and pass it to `<Visit setup>`.
