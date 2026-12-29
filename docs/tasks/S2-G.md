# S2-G: Theme editor

**Goal:** an administrator changes name, logo and colours on screen, with a preview.

**Needs:** S1-D, S2-0.

- Shows at once which colours are too hard to read, and suggests a near one that works.
- The login screen shows the theme before anyone has logged in, without giving the public access to the engine.

**Check:** a new theme without touching a file or restarting.

## Decided by the integrator

- Adding a kind of setup: a file in `clinic/internal/setup` that adds itself to `kinds` in `init`, a `Kind` in the list of `clinic/web/src/setup/kinds.ts` with an `Editor` that loads with `later()` of the kit, its name as `setup.name.<name>`, and its schema in `clinic/api/openapi.json`. `useSetup(kind)` gives a screen the setup in use. `EditSetup` does drafts, switching on, conflicts and earlier versions for every kind.
- The check in Go returns what it understood, and only that is kept. Limit every length and every number of things. Refuse what could stop the clinic, and test each refusal.
- What everybody loads first has 100 KB, and 92 are used. Keep yours to about 2 KB, and load the rest with `later()`.
- Browser tests that change a setup go in `clinic/e2e/setup-<lane>.spec.ts`. These run alone, after the others, and each puts the usual setup back.
- Shared files that you may touch, with as few lines as you can: `kinds.ts`, `App.tsx`, `text.ts`, `main.go`, `openapi.json`, `kit.css`. Everything else that belongs to another lane, ask for in your handoff.
- **Owns:** `kit/theme`, `kit/web/src/look.tsx`, the parts of `kit/server/server.go` about the look, `clinic/internal/setup/theme.go`, `clinic/web/src/theme`, `clinic/e2e/theme*` and `clinic/e2e/setup-theme.spec.ts`.
- One kind, `theme`, saved as `Basic`, with the fields of `theme.json`, but no css of its own and no file names. The logo is part of the setup, within its size limit, and only PNG, JPEG or WebP: an SVG can hold programs, so it stays in the theme folder. Check what a picture is by its content.
- `kit/theme` stays the only place that decides what is readable. The screen asks the server, or uses the same table and the same numbers, proven by a test.
- The login screen shows the theme before a login. The server keeps the last theme that it read with somebody's login, and nothing else. After a restart nobody has logged in yet, so keep a copy where `CLINIC_LOOK_CACHE` says, and without that setting show the theme folder's look until someone logs in. Never keep a token for it.
- The theme folder goes on working. A theme from the setup goes over it.
- A theme that can't be read never stops the app and never makes the setup screen itself unreadable: that screen always offers the way back to the usual look.

## Handoff

- **Works:**
- **Does not work yet:**
- **Last commit:**
- **Commands run, and results:**
- **Decisions, and why:**
- **Needed from the integrator:**
- **Next step:**
