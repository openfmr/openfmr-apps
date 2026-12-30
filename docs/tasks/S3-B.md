# S3-B: Appointments and check-in

**Goal:** the desk books a patient, sees the day, and checks the patient in; the nurse or doctor goes on from there.

**Owns:** `clinic/internal/appointments`, `clinic/web/src/appointments`, `clinic/internal/setup/appointments.go`, `clinic/web/src/setup/appointments.ts` and its editor, the block's file in `clinic/web/src/dashboard`, `clinic/e2e/appointments*`, `clinic/e2e/setup-appointments.spec.ts`. **Needs:** S3-0. **Test port:** 8102.

- **The day:** a table of all appointments of a day, for one person or everybody, with time, patient, reason and state. Another day is one step away. It says how old it is and can be read again.
- **Book:** find the patient, or register a new one without losing what was typed; choose the person, the day and one of the free times, or type a time. A reason is optional.
- **Change:** move, cancel with a reason, mark as "did not come". Each can be corrected.
- **Check in:** the patient is here. This starts the visit with the right kind of visit, linked to the appointment. Doing it twice gives one visit. The day shows how long somebody has been waiting.
- **Without an appointment** a visit starts as today.
- **On the patient's screen:** the next appointments. **On the start page:** a block "Appointments today", which a clinic can place like the others.
- **A setup of its own:** opening hours for each day of the week, days that are closed, how long an appointment takes, and the time zone. For everybody, and different for a person if needed. The usual one is tied to no country: no fixed weekend and no holidays.

**Check:** two people at two computers book the same person at the same moment: one gets the time, and the other is told and asked. A day when the clocks change, a computer in another time zone, and someone who may not see appointments.

## What the integrator found out

- **The engine accepts two appointments at the same time.** What works, tried on 2026-12-29: each bookable person has one `Schedule` record. A booking reads it, looks for appointments that overlap, and then saves the unchanged `Schedule` *with its version* and the new `Appointment` in one transaction. Every save raises the version, so the second of two bookings gets `412`: 25 of 25 times with two at once, and 25 appointments, not 50. Moving an appointment must do the same, for both people if it changes hands.
- After a `412`, look again. If the time is still free, book it without asking; if not, say who has it and ask.
- **No `Slot` records.** Free times are worked out from the setup and the appointments. Slots would have to be made ahead and changed with every change of the opening hours.
- The engine's search for `date` looks at the start only. To find what overlaps, read the day from its beginning, and mind an appointment that began the day before.
- **Times:** save with the offset of the clinic's time zone, and show them in it, never in that of the computer. If the two differ, say so. An hour can be missing or come twice when the clocks change.
- `Encounter.appointment` links a visit to its appointment, and the engine can search by it. Look there first, so that checking in twice finds the visit.
- S3-C owns the visits. Start one only through the contract from S3-0, and ask for what is missing there.
- State the reason for a visit nowhere in an address or a log.
- What is not part of this: reminders by message, repeated appointments, rooms, and patients who book themselves (S6).

## Handoff

**On `task/S3-B`, which begins at `task/S3-A`.** Review and merge S3-0 and S3-A first. S3-C was built at the same time on a branch of its own.

- **Works:**
  - **The day** (`/appointments`), for one person or everybody, with how long somebody has been here. It says how old it is, and is read again when somebody comes back to the tab.
  - **Booking**, also for a patient who is registered on the way. Free times come from the opening hours and the appointments, and another time can be typed.
  - **Moving, cancelling with a reason, "did not come" and putting back.** Putting back and moving look for a clash like booking does.
  - **Checking in** from the day, the appointment and the patient's screen. It asks for the kind of visit if there are several.
  - **The next appointments** of a patient, and the block "Appointments today". Reception has it on the usual start page; a clinic with a start page of its own adds it there.
  - **The setup `appointments`:** time zone, hours of each weekday, closed days and minutes, for the clinic and for a person.
- **How two bookings never get one time:** `book.go`, `atomic`. It reads the person's `Schedule` first, then looks for clashes, then saves both in one transaction. The `Schedule` has the id of the person, so there is only one.
- **Decisions, and why:**
  - **The contract asks for a day, not for two moments.** The server knows the clinic's time zone, so no screen has to work out where a day begins.
  - **Without a time zone in the setup, that of the computer counts,** and every screen says so. A guess on the server would book wrong times in silence.
  - **A typed time that the clocks leave out is refused, and one that comes twice is asked about.**
  - **Opening hours limit only what is offered.** Whoever books can type any time; the screen says if it is outside the hours or over.
  - **An appointment with a visit can't be changed,** because a visit can't be cancelled yet.
  - **A patient who has two appointments at the same time with different people** gets no warning.
- **Checked** on 2026-12-30, at a real engine:
  - All 154 browser tests passed, in parts, and the Go checks. Eleven tests are new. Six bookings of one time in the same moment, three times over: one got it each time.
  - Two older tests had to change: reception's start page has one more block, and a step named "Next appointment" was mistaken for the new panel "Next appointments".
  - `scripts/test.sh` itself ran only with the login tests, not with all in one go.
  - Looked at: the day, booking, one appointment, the start page and the setup in English on a desktop, and the day at 360 pixels in Arabic. After that only the names of the two ready-made hours in the setup and the empty field for minutes were corrected.
- **Shared files that changed:** `clinic/main.go`, `App.tsx` (rights for the screens), `clinic/api/openapi.json`, `kit/web/src/i18n.tsx` (`regional` can be used outside), `staff.go` (`bookable` in `GET /api/staff`), `patients.LineOf`, `NewPatient.tsx` and `PatientForm.tsx` (`done`, to register inside another screen), `DataBlock.tsx`, `EditSetup.tsx`.
- **Not done:**
  - Somebody who was checked in by mistake stays "here" until their visit is finished.
  - Closed days are for the dates that were typed, not for every year.
  - Nothing sets the appointment to `fulfilled`; the day reads from the visit that it is over.
  - The Arabic needs a native speaker. No security scan (HawkScan has no key).
- **Next step:** a review by someone who did not build it. Look first at `book.go` and `times.go`.
