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
  - Two people: the other value is shown with its unit, with "Use theirs" and "Use mine". If someone else finished the visit, what was typed stays readable.
  - Finishing first loads the newest state. If a colleague added, changed or removed something, the screen names it and asks again. A vital sign that appears twice shows its times.
  - An entry that was marked as a mistake elsewhere disappears. If it was being changed here, the text stays and can be saved as a new entry.
  - Values of other programs that we can't express (another unit, no unit, `<70 %`, two units in one blood pressure, only half of one) are shown as they were recorded and are read-only, on the server too. A new value can be recorded next to them.
  - A diagnosis that was ruled out is not shown. A visit with the state `unknown` says "Not known", and is neither called finished nor open for changes.
  - Decimal commas, digits of every script, `37.0` stays `37.0`, and nothing is converted.
- **Does not work yet:**
  - Nothing can be removed or marked as entered by mistake, neither a part nor a visit, and a finished visit can't be corrected.
  - **Finishing at the same moment as a colleague saves.** A part that arrives between the last look and the finish is recorded, and the finished screen names it, but the finishing person was not asked again. A part that passed the server's check just before the finish can arrive a moment after it, and is seen only when the visit is opened again. A transaction that saves the part together with the visit's version would close this.
  - Two first saves of the same part at the same moment can both be written (see `docs/engine-requests.md`).
  - Records from other programs: vital signs with other codes or without a number, diagnoses that were ruled out, and visits that are planned, cancelled or entered by mistake, are not shown.
  - "Required" is only checked on the screen, not by the server.
  - The Arabic needs a native speaker. Not tried with a screen reader or on a real phone.
- **Last commit:** see `git log task/S1-B`.
- **Commands run, and results (2026-12-29, after merging `task/S1-join`):** `OPENFMR_TEST_PORT=8112 scripts/test.sh`: everything passes, with 44 browser tests, 20 of them for visits. `visits-safety.spec.ts` has the errors that the review found. The script is 87.0 KB of the 100 KB allowed. Looked at in English at 1100 px and in Arabic at 360 px, but not at the new messages, nor at the read-only values.
- **Decisions, and why:**
  - **The note is a ClinicalImpression** (its `summary`): it is what a clinician thinks during a visit, as plain text that can still change. A DocumentReference is for finished files and would hide the text in base64. A signed or printed summary can become one in S4.
  - Every visit gets the class "ambulatory", because the app has no wards.
  - A corrected vital sign keeps the status `final`; the engine's history has the older value.
  - Changing the words of a diagnosis removes a code that another program gave it, because the code described the old words.
  - Limits belong to a unit, not to a vital sign, because 98.6 is right in °F and impossible in °C. They are listed below.
  - Finishing asks once more, because it can't be undone here.
  - A part of another visit or patient answers "not found"; a finished visit answers `409`.
  - LOINC's own names are used for the codes, and our words are in `code.text`. They were written from memory, not compared with LOINC's table.
- **For a clinician to check:** the limits below. They suit adults. For newborns and small children common values are questioned too, for example a blood pressure of 65 / 35. A clinic's setup can change "questioned", but not "refused".

  | | Questioned outside | Refused outside |
  |---|---|---|
  | Temperature | 35–40.5 °C, 95–105 °F | 10–50 °C, 50–122 °F |
  | Pulse, per minute | 40–200 | 0–400 |
  | Breaths, per minute | 8–60 | 0–200 |
  | Oxygen | 90–100 % | 1–100 % |
  | Blood pressure, upper | 80–200 mmHg | 10–400 mmHg |
  | Blood pressure, lower | 40–120 mmHg | 0–300 mmHg |
  | Weight | 2–250 kg, 4–550 lb | 0.2–700 kg, 0.4–1550 lb |
  | Height | 40–210 cm, 16–83 in | 10–300 cm, 4–120 in |
- **Needed from the integrator:**
  - Contract (`clinic/api/openapi.json`), fields that are only in answers. `VisitPart`: `shown` (text; the value as another program recorded it, then `value` and `unit` are absent), `unitMissing` (boolean), `recorded` (a date, with or without a time). `Visit` and `VisitLine`: `unclear` (boolean; the state is not known, `finished` is false, and nothing can be changed).
  - `kit/fhir`: transactions, for the race above.
  - Kit: `dl.facts` in two columns on a phone; one column pushes the vital signs down.
  - Layout classes in `visits.css`: a line with text and buttons, a value with its unit, and text that keeps its line breaks. Move them to the kit if S1-A needs them too.
- **Next step:** a review by someone else, then merge. After that, S2-F can store a clinic's own setup and pass it to `<Visit setup>`.
