# What we need from the engine

Generic features only. We never change the engine's repo; this list is for its maintainers.

| Needed | Why | Until then |
|---|---|---|
| Create only if absent with `PUT`: `If-None-Match: *` | A first save that arrives late must not undo a correction made since. Tried on 2d9d0e2 on 2026-12-29: `If-None-Exist` on `POST` works now, but **`If-None-Match: *` on `PUT` and `ifNoneMatch` in a transaction are ignored, and the record is overwritten**. Refusing them would be safer | The kit chooses a random id, looks first, then saves with `PUT`. Two saves at the same moment can still both happen |
| Sorting periods by their start, also the latest first | `_sort=-date` on `Encounter` goes by the end, and a visit that is not finished has none, so all of these tie. Tried again on 2d9d0e2 on 2026-12-29 | The start page reads the 100 visits that were saved last and sorts them itself |
| Patients may read free `Slot` and `Schedule` records | Booking in the patient portal | Patients ask for an appointment; staff book it |
| A rule that hides unreviewed results from patients | The portal must not show them | The portal's server will filter them |
| Updates without stopping | Hosting | Planned downtime |
| Wait for the database when starting | After a restart of the whole computer, `dev` stops with "connection refused" if PostgreSQL is a moment later. Seen on 2026-12-29 | Docker starts it again (`restart: on-failure`) |
| Rights for a part of a type, such as only starting an `Encounter` | Reception should start visits and not change or finish them. Scopes are for a whole type | The app's server refuses to finish a visit for whoever can't see what is in it |

## What we have got

Tried on 2d9d0e2 on 2026-12-29. No app uses these yet.

- **Messages when a record changes,** also when it is deleted, as signed webhooks. Creating and deleting a patient each sent one, with the type, the id and the version.
- **A management API** for tenants, login servers, access, webhooks and packages. Listing tenants, adding one, and adding a webhook worked. The rest was not tried.
- **`If-None-Exist`** when creating: the second time it answers with the record that is there.
