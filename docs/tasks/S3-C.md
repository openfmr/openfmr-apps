# S3-C: Allergies and prescriptions

**Goal:** a doctor prescribes with the patient's allergies in view, and is warned before a known one is overlooked.

**Owns:** `clinic/internal/medicines`, `clinic/web/src/medicines`, `clinic/internal/visits`, `clinic/web/src/visits`, `clinic/internal/summary`, `clinic/web/src/summary`, `clinic/internal/setup/workflow.go`, the visit steps' editor, `clinic/e2e/medicines*`, `clinic/e2e/visits*`, `clinic/e2e/summary*`. **Needs:** S3-0. **Test port:** 8112.

- **Allergies** belong to the patient, not to a visit: to what, what happens, how serious, whether it is certain. They can be corrected, ended, or marked as entered by mistake.
- **Three states that must never look alike:** "no known allergies", which somebody asked and recorded, with the date; "not asked yet"; and "could not be read". An empty list is never shown as "none".
- **They are always in view** at the top of the patient and of the visit.
- **Prescriptions** are a part that a step of a visit can have, like notes and diagnoses. Medicine, amount, how often, how long, and a note for the patient. Stop one, with a reason. The patient's screen shows what is prescribed now, with who and when.
- **Notes, diagnoses and prescriptions name who recorded them,** if the login has a person.
- **The warning:** if a medicine matches an allergy, by code or by words, the doctor must cancel or give a reason, which is kept with the prescription. The server checks this too. A setup can't switch it off.
- **It says what it can't do:** next to every prescription, "Compared by name only. Check the allergies yourself." A medicine under another name is not found.
- **If the allergies can't be read,** nothing can be prescribed without a reason either, and it says why.
- **The summary** shows allergies and current medicines, and its sentence that they are missing goes away.

**Check:** a matching allergy stops a prescription, also when it is recorded by a colleague while the doctor types, when it comes from another program, and when somebody calls the server without the screen. A nurse can look and not prescribe.

## What the integrator found out

- The engine leaves advice such as allergy warnings to apps, on purpose. All of it is ours.
- **An allergy needs `clinicalStatus`**, unless it was entered by mistake; the engine refuses it otherwise (rule `ait-1`). That includes "no known allergy".
- **"No known allergies" is a record,** with SNOMED CT 716186003. It stops counting as soon as an allergy is recorded. Decide with a test what shows if another program saved both.
- A prescription can name its doctor by words alone, but use the person of the login: `requester` is a Practitioner from S3-0.
- `_sort` takes one key, a record without a date sorts last, and `_include` must name the type. The [handoff of S2-A](S2-A.md) has the cases that the review found; the same ones will come up here.
- Between the check of the allergies and the save, a colleague can record one. Look once more after saving, and if one matches, warn at once and mark the prescription, rather than hiding it.
- `done` and `place` are in `workflow.go` and in `draft.ts`, and must stay alike when a new part is added.
- `dosageInstruction.text` holds what the patient reads. Keep numbers and units also as values if they were typed as such, so that nobody has to guess them later.
- What is not part of this: doses that are too high, medicines that don't go together, stock and printing (S4-B). The screen must not look as if it checked them.

## Handoff

**On `task/S3-C`, which begins at `task/S3-A`.** Review and merge that one first.

- **Works:**
  - **Allergies** at the top of the patient and of the visit: add, correct, end, mark as a mistake. "None known" has its date, its person and a way to take it back. "Not asked" and "can't be read" have sentences of their own.
  - **Prescribing** in a step of a visit, with all allergies beside the form. If one fits, or they can't be read, it needs a reason, which stays with the prescription. What is typed waits if the person opens another page, and keeps the visit from being finished.
  - **The server compares** before it saves, again after that, and each time that prescriptions are read. So an allergy that is recorded weeks later marks the prescription too.
  - **Summary:** the allergies in one line, and what is prescribed now, by whom and when, with the way to stop it. What is over shows on request.
  - **Names:** notes, diagnoses, prescriptions and allergies name who saved them last, if the login has a name.
  - **Steps of a visit** can have prescriptions. The usual visit and the ready-made ones have them.
- **What it compares:** codes, and words without accents, capitals and signs. The same word in both is enough, also inside a longer word, or with one wrong letter. So "folic acid" asks if the allergy is "acetylsalicylic acid". It misses other names and groups: penicillin does not find amoxicillin. The screen says so next to every prescription.
- **For the maintainer to decide.** These are the defaults now:
  - **Stopping is under the patient,** `/api/patients/{id}/prescriptions/{prescription}/stop`, not under the visit as the contract had planned. So a prescription without a visit, or of a finished one, can be stopped.
  - **A saved prescription can't be changed,** only stopped and written again, because the patient may have it on paper.
  - **Words only on the screen.** There is no list of medicines with codes, so a doctor's words are compared with an allergy's words. The server compares codes too, for callers that send one.
  - **A step with other parts is done without a prescription,** because most visits need none. A step with prescriptions alone waits for one, or for a reason to skip it, if it is required.
- **Also decided:**
  - If another program saved both an allergy and "none known", the allergy counts. If all allergies are over, "none known" counts only if somebody asked after they were recorded.
  - An allergy without words fits every medicine, because nobody can compare it.
  - A prescription whose time has passed shows as over, one day late. Its record doesn't change.
  - "No known *drug* allergy" and similar statements of other programs show as they are written, and don't count as "none known".
- **Clinics with their own steps** must add prescriptions to a step first. Until then nobody can prescribe there, and the step editor says so. Visits that began before keep their steps.
- **Shared files that changed:** `clinic/main.go` (one import, one line), `clinic/api/openapi.json` (the S3-C addresses and the lists of parts), `README.md`, `docs/tasks/README.md`, `clinic/web/src/setup/workflow.ts` (ready-made steps), `clinic/e2e/rights.spec.ts`, `setup-workflow.spec.ts` and `login.spec.ts` (names), `go.mod` and `go.sum`. The words for the new part of a visit are in `clinic/web/src/visits/text.ts`.
- **New:** `clinic/internal/dates`, moved out of `visits`, which `medicines` can't import. New dependency: `golang.org/x/text`, to take accents off letters.
- **First load:** 98.0 KB.
- **All tests:** the Go checks with the race detector and all 153 browser tests passed, run in parts, ten of them new. Two failures on the way: a test of the summary while the engine is away found three alerts in one panel. The line with the allergies has none of its own now, because the panel at the top has it, and the test was changed to match. The other was a run without the tests that make its patients. After that last change of the screen, the tests of the summary, medicines and rights, the first ones and those that stop the engine ran again; the others did not. `scripts/test.sh` itself was run only with the login tests.
- **Looked at:** patient, allergy form and prescribing on desktop in English and at 360 px in Arabic. A browser test goes through prescribing with the keyboard only, at 360 px in Arabic.
- **Not done:**
  - Two people who save the same new record in the same moment: see [engine requests](../engine-requests.md).
  - More than 1,000 prescriptions of one patient are not all shown, and the screen says so. More than 1,000 allergies count as "can't be read".
  - A clinician has not checked the comparison or the words of the warning, and the Arabic needs a native speaker.
  - No security scan (HawkScan has no key).
- **Next step:** a review by someone who did not build it.
