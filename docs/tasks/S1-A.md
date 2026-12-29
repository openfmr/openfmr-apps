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
  - Possible duplicates show while typing, and before the first save if that was faster. Their links open in a new tab. If the search for them fails, the form says so, and saving goes on.
  - After a lost answer, saving again makes one patient, and never undoes or loses what was changed or cleared in between, also when editing.
  - Two people editing: a table shows what is saved now next to what was typed. Fields that only the other person changed are taken over; the typed ones stay.
  - Only the name, phone and address that were read are changed, found by their value. All others stay, and so do identifiers, contacts and unknown parts.
  - Phones, addresses and names whose time has ended are not shown as current. The preferred phone comes first.
  - Inactive and deceased patients are marked in the list, among possible duplicates and on their own screen.
  - What was typed survives the end of a login. Leaving asks first. While saving, the form says so and takes no typing.
  - The list never offers people from an older search as links, ignores late answers, and tells screen readers how many were found.
  - `patients/fields.ts` describes the form. The form, its checks, the facts and the comparison all follow it, and it is passed in as `setup`.
- **Does not work yet:**
  - Someone who may only look learns that they can't save only when they press Save.
  - Duplicates written in another script or spelled differently ("Mohamed", "Muhammad") are found only by the same phone, or the same birth date and another shared name. Phones must be written the same way. Only the 100 newest patients of each search are compared, so without a birth date an older one with a very common name can be missed.
  - If the search for duplicates fails only at the moment of saving, the notice is there just until the patient is saved.
  - A new name is shown as given name, then family name, which is wrong for some languages, such as Chinese. A whole name that is already recorded keeps its order.
  - Only one phone and one address can be seen and changed. After clearing a phone, the next one of the record shows up.
  - A first save that is held up and arrives after a second one overwrites it (see `docs/engine-requests.md`).
  - Hidden and required fields, and the kinds `number` and `yesNo`, are built but have no browser test; the server's side of hidden fields has one.
  - The Arabic needs a native speaker. No screen reader was tried, only axe and the keyboard.
- **Last commit:** the one with this handoff, on `task/S1-A`, with `task/S1-join` merged in.
- **Commands run, and results (2026-12-29):** `OPENFMR_TEST_PORT=8102 scripts/test.sh`: Go, screens, website and all 43 browser tests pass, also with the files side by side (19 of them in `patients.spec.ts`). Looked at the comparison after a conflict again at 1100 px and at 360 px in Arabic.
- **Decisions, and why:**
  - The form sends what it had read (`read`) next to what was typed. If the entry that was read is gone, clearing it counts as done, and a new value gets an entry of its own, so that no other entry is ever overwritten.
  - After a lost answer the form first sends the same try again, with its old version. The server then only says whether it was done; it can't save anything. Only afterwards the form saves what was typed since.
  - Remarks go with the value they are about: the period and extensions of a phone or address, the period of a name, `_birthDate`, `_gender`, `_family`. Extensions of a whole name stay, because they can say in which order it is written.
  - A name recorded only as a whole stays whole until somebody types a family name.
  - A birth date before 1850 or in the future is refused, because it usually comes from another calendar. An odd old date doesn't stop other corrections.
  - A changed address replaces its street, city and other parts by the text, because they would contradict each other.
  - A hidden field that has a recorded value still shows on the patient's screen, following rule 9. If a setup hides both names, the form shows them anyway.
  - Presses on Save in the first 0.7 seconds after possible duplicates appear are ignored, so that a double click can't answer that question.
- **Changed outside this area, as agreed:** `PatientForm`, `Patient` and `PatientLine` in `clinic/api/openapi.json`; `Choice` in `kit/web/src/ui.tsx` (`required`, `readOnly`, and its mistake is announced).
- **Needed from the integrator:** `/api/session` could say whether someone may save, so that buttons they can't use are not offered.
- **Next step:** review and merge. S2-D builds on `fields.ts`.
