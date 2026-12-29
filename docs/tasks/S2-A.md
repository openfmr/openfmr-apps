# S2-A: Summary of a patient

**Goal:** whoever opens a patient sees the last vital signs, the diagnoses and the last notes, without opening one visit after the other.

**Owns:** `clinic/internal/summary`, `clinic/web/src/summary`, `clinic/e2e/summary*`. **Needs:** S2-D, S2-F. **Contract:** `GET /api/patients/{id}/summary`.

- On the patient's screen, between the details and the visits. Everything leads to the visit it comes from.
- **Vital signs:** for each one the last value and the one before, with their times, in the order that the clinic chose. One that was measured long ago still shows, whatever was recorded since. A hidden one shows if it was recorded.
- **Diagnoses:** the newest first. The same words appear once, with when they were last recorded and how often. One that is over, or was never certain, says so.
- **Notes:** the last three. A long one is cut off visibly, and the visit has all of it.
- What was entered by mistake or ruled out never shows, and neither does anything from a visit that was entered by mistake. What another program recorded shows as it was recorded, also without a visit.
- What is cut off says so. What failed or is not allowed never looks like "nothing recorded".
- It says that it holds no allergies and no medicines, so that nobody takes their absence for "none".

**Check:** browser tests with several visits, with records of other programs, without permission for a part, and with the engine out of reach.

## Decided by the integrator

- One request for the screen. The server asks the engine for the parts at the same time: one search for each vital sign, because one search for all would lose what is measured seldom.
- A part that the engine refuses is named, and the others show. Any other failure fails the whole summary, which can be tried again.
- `visits.partOf` already reads the records. Split what checks the visit from what reads the record, and use the second half. The visits themselves must not change.
- What everybody loads first is nearly full: the summary and its words load with `later()`.
- The clinic arranges vital signs in the visit form. The summary has no setup of its own yet; its parts are a list of definitions, so that it can get one.
- Test port 8162.
