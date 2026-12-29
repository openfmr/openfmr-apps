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
