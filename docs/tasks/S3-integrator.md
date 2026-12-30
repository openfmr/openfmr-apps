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

## After the walkthrough

- **Changed in the app:** prescribing asks once when the dose is empty, the allergy warning says what it means, the setup screen is called "Appointment times and opening hours", and the setup page lists what is needed before the first booking.
- **Checked again,** in parts, at a real engine: all browser tests passed. One setup test ran out of time on a very busy computer and passed alone. No Go code changed. First load is still 98.5 KB.
- **New:** `website` with `deploy/site` (openfmr.com), and `deploy/demo` (for demo.openfmr.com; until that has a DNS record, `/demo` in `deploy/site/nginx.conf` leads to an sslip.io address). The website's own check passes at 360, 768 and 1360 pixels.
- **When this is on `main`:** take `-b task/S3-all` out of the command in `website/index.html`.
