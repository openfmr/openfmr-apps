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
  - After a lost answer, saving again makes one patient. It goes on from what arrived, and asks first if someone else changed the patient since and there is still something to save.
  - Two people editing: a table shows what is saved now next to what was typed. Fields that only the other person changed are taken over; the typed ones stay.
  - Two people at one phone, address or name: `TestEveryMeeting` in `decide_test.go` is the table of mine (unchanged, changed, cleared, new), theirs (nothing, changed, removed, another one added) and my first try (answered, answer lost, never arrived). `TestEveryMeetingAtABirthDate` does it for a single value. `TestChangeKeepsTheRest` covers the other entries and the unknown parts of the record.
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
- **Last commit:** the one with this handoff, on `task/S1-A`, with `task/S1-join` (73eed87) merged in.
- **Commands run, and results (2026-12-29):** `OPENFMR_TEST_PORT=8102 scripts/test.sh`: Go, screens, website and all 59 browser tests pass (25 of them in `patients.spec.ts`). The new words "Removed by someone else" in the comparison were checked by a browser test and axe, but not looked at on a phone or in Arabic; the table around them is unchanged.
- **Decisions, and why:**
  - The server alone decides what two people's changes come to (`decide.go`). The form sends everything the server knew when it read the patient (`read`, with all current names, phones and addresses), what is typed, and its tries whose answers got lost (`tried`). In doubt the answer is 409, and `POST /api/patients/{id}/compare` says how the form goes on.
  - If an entry that was read is gone and a new one is there, nobody can tell whether it was corrected or replaced, so the person sees both. Saving again then changes the new one. If nothing new is there, a typed value gets an entry of its own.
  - After a clear whose answer got lost, a new number may be a colleague's correction of another one. The form then asks and goes on with that number, so saving again keeps it, and whoever wants it gone clears it again. A number typed instead gets an entry of its own if fewer numbers came than went (`TestNeverLosesWhatAColleagueDid`).
  - A form whose `read` lacks its lists is asked whenever the record was saved since, and never replaces a value that it didn't name.
  - After several lost answers in a row the form can ask although nobody else changed anything. That is on purpose: it can't tell the two apart.
  - A whole name is corrected only where the old part stands as a whole word. If it can't be found, the whole text goes, and the given and family name stay. Scripts written without spaces have no word limits, so there one single match counts.
  - Remarks go with the value they are about: the period and extensions of a phone or address, the period of a name, `_birthDate`, `_gender`, `_family`. Extensions of a whole name stay, because they can say in which order it is written.
  - A name recorded only as a whole stays whole until somebody types a family name.
  - A birth date before 1850 or in the future is refused, because it usually comes from another calendar. An odd old date doesn't stop other corrections.
  - A changed address replaces its street, city and other parts by the text, because they would contradict each other.
  - A hidden field that has a recorded value still shows on the patient's screen, following rule 9. If a setup hides both names, the form shows them anyway.
  - Presses on Save in the first 0.7 seconds after possible duplicates appear are ignored, so that a double click can't answer that question.
- **Changed outside this area, as agreed:** the patient schemas, `PUT /api/patients/{id}` and `/compare` in `clinic/api/openapi.json`; `Choice` in `kit/web/src/ui.tsx` (`required`, `readOnly`, and its mistake is announced).
- **Needed from the integrator:** `/api/session` could say whether someone may save, so that buttons they can't use are not offered.
- **Next step:** review and merge. S2-D builds on `fields.ts`.
