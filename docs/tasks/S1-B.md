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
- **Does not work yet:**
- **Last commit:**
- **Commands run, and results:**
- **Decisions, and why:**
- **Needed from the integrator:**
- **Next step:**
