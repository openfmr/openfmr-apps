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

- **Works:** under Clinic setup, an administrator changes name, logo, colours (light and dark), first mode, spacing, menu, text size, corners and font, with a preview. Colours that are hard to read are named at once, refused, and near ones are suggested that work together. Switching on changes the open app without a restart; others get it when they open or change a screen, at most a minute later. The login screen shows it, and after a restart too with `CLINIC_LOOK_CACHE`. A damaged look gives the theme folder's, with a message, and "Switch on" then repairs it.
- **Does not work yet:**
  - Icon, font file and own styles only come from the theme folder. Its own styles come last and are not checked, so they can undo a choice made on screen.
  - A clinic can't choose "no logo" over a folder that has one.
  - If a slow read of the old look ends after a new one was switched on, the login screen can show the old look until the next person opens a screen.
  - With several copies of the app, each learns a new look only when somebody uses that copy.
  - The preview doesn't show the larger controls of touch screens. The button of the file field has the browser's language, not the app's.
  - The Arabic was not checked by a native speaker. Only Chrome was tried.
- **Last commit:** the one with this handoff.
- **Commands run, and results:** `OPENFMR_TEST_PORT=8142 scripts/test.sh` on 769a466, after which only this file changed: go, engine and screens ok, 83 browser tests passed. 92.9 of 100 KB load at first. Looked at in Chrome: desktop, 360 px, Arabic, dark. The keyboard was tried by the browser tests only.
- **Decisions, and why:**
  - The screen asks the server (`POST /api/look/check`, needs a login) what is hard to read, so the table and numbers are only in `kit/theme`. The logo is not sent for that, and nothing is kept.
  - The setup names only what differs from the theme folder. So a changed folder can make it unreadable; then it counts as damaged.
  - A suggestion changes as few of the chosen colours as possible, each to the nearest darker or lighter one. If they don't go together at all, it starts from the usual ones. A test tries random colours.
  - "Good", "attention" and "wrong" are now checked on the page background too, because the setup screen shows them there. A theme folder with such colours is now refused when the app starts.
  - The browser draws a logo anew as a PNG of at most 960 by 160 pixels, so any photo fits and its hidden data, such as the place, is gone. The preview draws it on a canvas, so the page rules stay as they are.
  - The server takes a logo by its content: PNG, JPEG or WebP, 140 KB, 2048 by 2048 pixels. Its address changes with its content.
  - The theme editor keeps the usual font for itself, because a clinic could choose a font that has only signs.
  - The cache file holds only the setup of the look, never a token. If it can't be read or written, the app goes on.
  - The editor's words are in `editorText.ts`, which loads with it.
- **Needed from the integrator:** look at two lines outside this lane. `EditSetup.tsx`: over a damaged setup, the usual one can be switched on (for every kind). `InUse.tsx`: no message about the look for somebody who may not read its setup, because everybody sees the look anyway. `scripts/dev.sh` could set `CLINIC_LOOK_CACHE`.
- **Next step:** review by someone else.
