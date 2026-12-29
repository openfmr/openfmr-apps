# S1-A: Patients

**Goal:** a receptionist registers a person, finds them again and corrects a mistake.

**Owns:** `clinic/internal/patients`, `clinic/web/src/patients`, `clinic/e2e/patients*`. **Needs:** S1-0. **Contract:** `/api/patients/*`.

- Only one name is required, and nothing else. Birth dates may be a year or a month.
- Show possible duplicates before saving, never block.
- Pressing Save twice, or again after a lost answer, makes one patient (`fhir.CreateAs`).
- Two people editing: the second one sees what changed and loses nothing they typed.
- Editing keeps other names, identifiers and contacts of the record.

**Check:** browser tests for all of these, with a Latin and a non-Latin name.

## Handoff

- **Works:**
  - Register, view and edit, with "New patient" on the list and links from the list. `PatientVisits` is on the patient's screen.
  - A birth date may be a year, a month or a day. Digits of any script are accepted.
  - Possible duplicates show while typing, and before the first save if that was faster. Their links open in a new tab. If the search for them fails or takes over 4 seconds, saving goes on.
  - Saving twice, or again after a lost answer, makes one patient, also if the form was corrected in between.
  - Two people editing: a table shows what is saved now next to what was typed. Fields that only the other person changed are taken over; the typed ones stay.
  - Other names, phones, identifiers, contacts, extensions and unknown parts stay when someone edits.
  - What was typed survives the end of a login. Links and closing the page ask before losing it.
  - The list never offers people from an older search as links, ignores late answers, and tells screen readers how many were found.
  - `patients/fields.ts` describes the form. The form, its checks, the facts and the comparison all follow it, and it is passed in as `setup`.
- **Does not work yet:**
  - The browser's Back button and "Log out" lose what was typed without asking.
  - Someone who may only look learns that they can't save only when they press Save.
  - Duplicates written in another script or spelled differently ("Mohamed", "Muhammad") are found only by the same phone, or the same birth date and another shared name. Phones must be written the same way. Only the 50 newest patients of each search are compared. If the search for duplicates fails, nobody is told.
  - A new name is shown as given name, then family name, which is wrong for some languages, such as Chinese. A whole name that is already recorded keeps its order.
  - After clearing a phone, the next phone of the record shows up. Only one phone and one address can be seen and changed.
  - Only the usual setup was tried in a browser. Hidden and required fields, and the kinds `number` and `yesNo`, are built but have no browser test; the server's side of hidden fields has one.
  - The Arabic needs a native speaker. No screen reader was tried, only axe and the keyboard.
- **Last commit:** the one with this handoff, on `task/S1-A`, with `main` merged in.
- **Commands run, and results (2026-12-29):** `OPENFMR_TEST_PORT=8102 scripts/test.sh`: Go, screens, website and all 20 browser tests pass (11 of them in `patients.spec.ts`). Looked at pictures at 1100 px in light, dark and with `CLINIC_THEME=themes/example`, and at 360 px in Arabic.
- **Decisions, and why:**
  - Registering an id that already holds something else answers `409`. The form then compares it with what it sent before, and saves the correction by itself if the record is its own.
  - A birth date before 1850 or in the future is refused, because it usually comes from another calendar. An odd old date doesn't stop other corrections.
  - A changed address replaces its street, city and other parts by the text, because they would contradict each other. A changed name keeps a written whole name only if its order can be followed.
  - A hidden field that has a recorded value still shows on the patient's screen, following rule 9. If a setup hides both names, the form shows them anyway.
  - The second half of a double click doesn't count as "save as a new patient": presses in the first 0.7 seconds after possible duplicates appear are ignored.
- **Needed from the integrator:**
  - `openapi.json`: remove `x-planned` from the S1-A addresses; allow an empty `gender`, which the form sends for "not recorded".
  - Kit: a way for a form to ask before Back and "Log out"; a class for a few small fields in one row (`PartialDate` borrows `.actions`); a red border for `select[aria-invalid]`; `formatDate` writes "April 5, 1990" for `en`, whatever the region of the browser.
  - `/api/session` could say whether someone may save, so that buttons they can't use are not offered.
- **Next step:** a review by someone else, then merge. S2-D builds on `fields.ts`.
