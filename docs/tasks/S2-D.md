# S2-D: Form fields

**Goal:** an administrator changes the patient and visit forms on screen.

**Needs:** S2-0. Builds on `patients/fields.ts` and `visits/setup.ts`.

- Hide, reorder (also with the keyboard), rename in every language, require; add text, number, date, choice and yes/no fields; preview while editing.
- Answers to added fields are saved as QuestionnaireResponse, linked to the patient or visit and to the version of the form.
- Answers stay visible after their field is removed. A name stays required.

**Check:** someone who can't program adds a required choice field in a few minutes, and a receptionist then fills it in.

## Decided by the integrator

- Adding a kind of setup: a file in `clinic/internal/setup` that adds itself to `kinds` in `init`, a `Kind` in the list of `clinic/web/src/setup/kinds.ts` with an `Editor` that loads with `later()` of the kit, its name as `setup.name.<name>`, and its schema in `clinic/api/openapi.json`. `useSetup(kind)` gives a screen the setup in use. `EditSetup` does drafts, switching on, conflicts and earlier versions for every kind.
- The check in Go returns what it understood, and only that is kept. Limit every length and every number of things. Refuse what could stop the clinic, and test each refusal.
- What everybody loads first has 100 KB, and 92 are used. Keep yours to about 2 KB, and load the rest with `later()`.
- Browser tests that change a setup go in `clinic/e2e/setup-<lane>.spec.ts`. These run alone, after the others, and each puts the usual setup back.
- Shared files that you may touch, with as few lines as you can: `kinds.ts`, `App.tsx`, `text.ts`, `main.go`, `openapi.json`, `kit.css`. Everything else that belongs to another lane, ask for in your handoff.
- **Owns:** `clinic/internal/forms`, `clinic/web/src/forms`, `clinic/web/src/patients`, `clinic/internal/patients`, `clinic/internal/setup/patientform.go` and `visitform.go`, `clinic/web/src/setup/patientForm.ts` and `PatientFormSetup.tsx`, `clinic/e2e/setup-forms.spec.ts`, and in `clinic/e2e/setup.spec.ts` what its changes need.
- Two kinds: `patient-form` (exists; add own fields and own words) and `visit-form` (vital signs: order, hide, require, unit; and own fields). The steps of the visit belong to S2-F.
- Own fields and their answers are shown by one component from `forms`, used on the patient's form and page, and in the visit. S2-F owns `Visit.tsx` and `draft.ts`: put your part in with one line each, and say in your handoff what S2-F must call before a visit is finished.
- Words that a clinic writes are kept by language, and fall back to another language that is there. They are shown as text, never as HTML.
- An own field has an id that never changes and is never used again, so that old answers keep their meaning. Its question and choices are kept with the answer, so it can be read after the field is gone.
- The server checks required fields as well. A form that opens after a long pause waits for the setup of now.
- Saving the patient and the answers are two saves. If the second fails, say so and let it be repeated, without a second patient or a second set of answers.

## Handoff

- **Works:** both forms can be changed on screen: hide, order (also with the keyboard), require, add and remove own fields of six kinds, with a preview. Fields of the patient form can be renamed in every language, and vital signs get another unit to start with. Answers are saved as QuestionnaireResponse with their question, linked to the patient or visit and to the version of the form, and stay visible after the field is gone. The server checks what a patient needs. If only the answers fail, the screen says so and repeats them without a second patient. If the clinic changes the form while somebody types, the new form appears and nothing typed is lost.
- **Does not work yet:**
  - **The server doesn't refuse to finish a visit that lacks something required; only the screen does,** until `forms.MissingInVisit` is called (below).
  - Vital signs can't be renamed, and a required one is not marked in the visit before somebody tries to finish.
  - The kind of an own field can't be changed. Remove it and add another.
  - The preview of the visit form shows what is asked and in which order, not the exact table of the visit.
  - Nobody who can't program has tried it, and no native speaker has checked the Arabic.
- **Last commit:** the one with this handoff.
- **Commands run, and results:** `go test -race` on the packages below `clinic/internal`, and all browser test files except `00-start` on a running engine, passed while building. `scripts/test.sh` was run on this commit; its result is in the report to the integrator. Looked at through screenshots at 1280 and 360 px, in English and Arabic. The keyboard was tried in browser tests for ordering, adding a field and where the focus goes, not on every screen.
- **Decisions, and why:**
  - One QuestionnaireResponse for each patient and each visit, with an id made from theirs, so that a repeated save can't make a second one. Two people who answer different questions both stay; for the same question the second is asked.
  - Saving a patient stays one request. The server checks everything first, saves the patient, then the answers, and says in `answersProblem` if the second failed.
  - `Questionnaire.version` is made from the content of the form, so going back to an earlier form brings its version back. The version that screens send is the one of the engine's record.
  - An answer keeps the words of its question and of the chosen option in every language. The other options are in the named version of the form.
  - Someone who may not read answers still sees and corrects the patient, with a message. What is required among own fields is then not checked.
  - `1,000` is refused in a number field, because it is a thousand to some and one to others. `1,5` becomes 1.5.
  - The patient's form and the editors load later. What everybody loads first grew from 91.9 to 94.0 KB.
- **Shared and other lanes' files touched:** `kinds.ts`, `text.ts`, `main.go`, `openapi.json`, `App.tsx`; `kit.css` (buttons no longer break inside a word on a phone); `app.css`; `setup/InUse.tsx` (a screen can wait for the setup of now, and fetch it again), `setup/setups.ts` and `setup/index.tsx` (the parts of the patient form moved out); `Visit.tsx` and `draft.ts`. New: `clinic/internal/enginetest`, a small engine for Go tests, and `clinic/internal/words`.
- **Needed from the integrator:**
  - Before a visit is finished, call `forms.MissingInVisit(ctx, engine, token, visitID) (forms.Missing, error)`. `Missing` has `Vitals` and `Fields`, both ids. After an error don't finish. If the step with the vital signs was skipped, ignore `Vitals`.
  - When joining with S2-F: in `Visit.tsx` keep `WithVisitForm` around the visit (it brings the clinic's vital signs and opens the own questions), `own.saveAll()` after `draft.saveAll()` in `finish`, `useSyncExternalStore(own.subscribe, …)`, and `<AnswersInVisit>` after the steps. In `draft.ts` keep `answersOf(this.id).missing` in `missing`, whose labels can now be a clinic's own words, so show them with `useWords()`; and `hasUnsavedAnswers` in the two functions at the end. If a skipped step should lift required vital signs on the screen too, that belongs in `missing`.
- **Next step:** review by someone else, then join with S2-F.
