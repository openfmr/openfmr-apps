# S2-setup: finding the way through Clinic setup

The maintainer tried the setup and did not understand it, although everything works. The rehearsal for [the check of S2](S2-check.md) found the same places. This changes how the setup explains itself, not what it can do.

**Touches shared files:** `kit/web/src/frame.tsx`, `kit/web/src/kit.css`, `clinic/web/src/App.tsx`, `clinic/web/src/roles.ts`. **Test port:** 8142.

## Handoff

- **Works:**
  - The list in *Clinic setup* says what each part is for, how to begin, and which draft is not switched on yet.
  - *Start page* opens on the role of the person, says which role that is, and after switching on says whose page changed and whether one's own did.
  - "Arrange this page" leads administrators to the setup of the start page. Others don't see the link.
  - The toolbar with "Switch on", "Save draft" and "Finish visit" stays in sight, except on a low window. While there is a draft it says "The clinic doesn't work with this yet."
  - A new step is called "New step", and "Required" is also next to its name.
- **Does not work yet:** nobody has tried it with a real person, a screen reader or a real phone. The Arabic needs a native speaker. A step still can't ask for a date.
- **Decisions, and why:**
  - The list reads each part from `/api/setup/{name}`, which already has the draft, so the server and the contract are as before. If one can't be read, it says so.
  - The toolbar stays only on screens that ask for it with `staying`. Their messages are at the top, so these screens call `toTop()` when one appears.
  - A new step gets its name only in the language of the screen. A name in every language would stay in those that nobody changed, and hide the real one.
  - The bar says "The clinic doesn't work with this yet", not "Nobody sees this": other administrators can see a saved draft.
- **Next step:** a review by someone who did not build it, then the check with two people. In card 2 of the check, the hint for task 2 can be shorter: the setup now opens on *Administrator*.
