# S3 – Handoff of the integrator

**`task/S3-all` joins `task/S3-B` and `task/S3-C`,** which both begin at `task/S3-A`. It is for trying all of S3 in one app. It is not on `main`, and nobody has reviewed it.

- **Review in this order:** `task/S2-setup`, `task/S3-0`, `task/S3-A`, `task/S3-B`, `task/S3-C`, then the joining commit here.
- **Joined by hand:** `README.md`, `clinic/api/openapi.json`, `clinic/main.go` and the list of tasks. Both sides only added things, and both were kept. If a review changes a branch, merge it into this one again.
- **New:** a test in `clinic/e2e/journey.spec.ts` that goes through both parts: check in a booked patient, record an allergy, prescribe despite it, finish the visit.
- **Checked** on 2026-12-30, at a real engine:
  - The Go checks with the race detector, and all 165 browser tests, run in parts: 8 first, 93 main, 57 setup, 4 login, 3 that stop the engine.
  - The login tests needed a second run. In the first, on a very busy computer, the login server did not start within five minutes.
  - `scripts/test.sh` itself ran only with the login tests, not with all in one go.
  - The patient's screen with both parts, on a desktop in English and at 360 pixels in Arabic.
- **First load:** 98.5 KB of 100 KB. The next lane has little room.
- **Open:** the reviews, the check of S2 with people, a clinician for the allergy warning, a native speaker for the Arabic, a security scan (HawkScan has no key).
