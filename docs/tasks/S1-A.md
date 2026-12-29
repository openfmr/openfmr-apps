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
- **Does not work yet:**
- **Last commit:**
- **Commands run, and results:**
- **Decisions, and why:**
- **Needed from the integrator:**
- **Next step:**
