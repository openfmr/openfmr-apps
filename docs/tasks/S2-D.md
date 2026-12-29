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

- **Works:**
- **Does not work yet:**
- **Last commit:**
- **Commands run, and results:**
- **Decisions, and why:**
- **Needed from the integrator:**
- **Next step:**
