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
