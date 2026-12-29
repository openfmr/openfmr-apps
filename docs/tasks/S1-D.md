# S1-D: Application look and themes

**Goal:** the app looks like software for work, and a clinic can change the look without programming.

**Owns:** `kit/theme`, `kit/web/src/look.tsx`, `frame.tsx`, `kit.css`, `themes`.

## Handoff

- **Works:** `Frame`, `Page`, `Panel`, `Status` and the `table`, `facts` and `form` styles; light and dark; three spacings; menu at the side or top; a theme folder (`CLINIC_THEME=themes/example`) with name, logo, font, colours, corners and own CSS; a settings screen for one person's colours and spacing. A theme with unreadable colours is refused, with the reason.
- **Does not work yet:** a changed theme folder needs a restart of the app. The clinic's own CSS is not checked for readable colours.
- **Commands run, and results (2026-12-29):** `scripts/test.sh`: everything passes, with 8 browser tests. The example theme and one with its own CSS were looked at in Chrome.
- **Decisions, and why:** the theme is a folder, not a record in the engine, because the login screen needs it before anyone has logged in. All our styles are in a CSS layer, so a clinic's own styles always win.
- **Next step:** none. Changing the look on screen is in [S2-G](S2-G.md).
