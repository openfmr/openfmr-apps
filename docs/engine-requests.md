# What we need from the engine

Generic features only. We never change the engine's repo; this list is for its maintainers.

| Needed | Why | Until then |
|---|---|---|
| Create only if absent: `If-None-Exist`, or `If-None-Match: *` on `PUT` | A lost answer must not make a second patient. Tried on 2026-12-29: `If-None-Exist` answers `501`, but **`If-None-Match: *` is ignored and the record is overwritten**. Refusing it would be safer | The kit chooses a random id, looks first, then saves with `PUT`. Two saves at the same moment can still both happen |
| Transactions | A visit is several records | Separate saves in a safe order; an unfinished visit says so |
| Telling others that a record changed, including deletions | Automation, live lists | Asking again regularly, in one place |
| Management API for tenants, users, access and packages | Admin console, hosted sign-up | An operator uses the engine's commands |
| Patients may read free `Slot` and `Schedule` records | Booking in the patient portal | Patients ask for an appointment; staff book it |
| A rule that hides unreviewed results from patients | The portal must not show them | The portal's server will filter them |
| Updates without stopping | Hosting | Planned downtime |
| Wait for the database when starting | After a restart of the whole computer, `dev` stops with "connection refused" if PostgreSQL is a moment later. Seen on 2026-12-29 | Docker starts it again (`restart: on-failure`) |
