# What we need from the engine

Generic features only. We never change the engine's repo; this list is for its maintainers.

| Needed | Why | Until then |
|---|---|---|
| Create only if absent: `If-None-Exist`, or `If-None-Match: *` on `PUT` | A lost answer must not make a second patient, and a first save that arrives late must not undo a correction made since (the review of S0 showed both). Tried on 2026-12-29: `If-None-Exist` answers `501`, but **`If-None-Match: *` is ignored and the record is overwritten**. Refusing it would be safer | The kit chooses a random id, looks first, then saves with `PUT`. Two saves at the same moment can still both happen |
| Sorting periods by their start, also the latest first | `_sort=-date` on `Encounter` goes by the end, and a visit that is not finished has none, so all of these tie. Tried on 2026-12-29 | The start page reads the 100 visits that were saved last and sorts them itself |
| Telling others that a record changed, including deletions | Automation, live lists | Asking again regularly, in one place |
| Management API for tenants, users, access and packages | Admin console, hosted sign-up | An operator uses the engine's commands |
| Patients may read free `Slot` and `Schedule` records | Booking in the patient portal | Patients ask for an appointment; staff book it |
| A rule that hides unreviewed results from patients | The portal must not show them | The portal's server will filter them |
| Updates without stopping | Hosting | Planned downtime |
| Wait for the database when starting | After a restart of the whole computer, `dev` stops with "connection refused" if PostgreSQL is a moment later. Seen on 2026-12-29 | Docker starts it again (`restart: on-failure`) |
