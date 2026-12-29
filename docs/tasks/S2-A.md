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

## Handoff

- **Works:**
  - The patient's screen shows the summary between the details and the visits: vital signs (last and before), diagnoses, the last three notes. It loads by itself, and can be tried again if it failed.
  - A vital sign is found however long ago it was measured. Records without a visit show without a link, and so do those of a visit that has no screen, such as a planned one.
  - A note has the clinic's own name of its step, so that a nurse's and a doctor's can be told apart.
- **Does not work yet:**
  - No allergies, medicines (S3), or answers to the clinic's own questions.
  - Oxygen is only found under the code that this app uses (2708-6), like in a visit. Other programs often use 59408-5.
  - Blood pressure is only found as one record with two values, like in a visit, not as two records.
  - Two diagnoses are the same only if their words are, apart from capitals and spaces.
  - An id that no patient has gives an empty summary, not "not found". The screen loads the patient first.
  - A clinic can't arrange the parts of the summary, only the vital signs in it, through the visit form.
  - A native speaker has not checked the Arabic. Not tried with a screen reader or on a real phone.
- **Decisions, and why:**
  - `_include` names the type (`Observation:encounter:Encounter`). Without it the engine refuses everybody but administrators, because the reference could also lead to other records. A browser test logs in as a nurse for this.
  - The engine puts a period without an end before everything else, so the server sorts what it got once more.
  - What was recorded in a visit that was entered by mistake is left out. What was recorded in one that was cancelled or planned counts, because somebody did measure it.
  - The review found that records of other programs could be missing or ranked wrongly. Each case has a test now: those without the date that the engine sorts by are asked for separately; a value without any date is never called the one before; references are read in every form; what can't be shown is mentioned; a visit is linked only if its screen shows the record; a note without such a visit is not cut.
  - The engine sorts by the end of a date, so periods without an end, and years alone, come first. The summary reads on until nothing unseen can be newer, up to 500 records, and says so if that was not enough.
  - Not handled: a record that names a visit on another server, whose id is also here. It is treated like the visit here.
  - Not handled: with more than 100 diagnoses, some dated with a year alone, the newest state of one can be among those not read. "There are older ones" shows then.
  - If the visit of a record was deleted, the record still shows, without a link: hiding a real value would be worse.
  - The newest record of a diagnosis says whether it is over or uncertain.
  - `visits.ReadPart` is the half of `partOf` that reads a record. `partOf` still checks the visit, and visits behave as before.
