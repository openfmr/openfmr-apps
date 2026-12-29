// Whatever a screen keeps in memory must be gone before the next person uses this browser.

const cleaners = new Set<() => void>()

/** Runs when someone logs out, or another person logs in. Not when a login only ran out. */
export function whenPersonLeaves(clean: () => void) {
  cleaners.add(clean)
  return () => void cleaners.delete(clean)
}

export function personLeft() {
  for (const clean of cleaners) clean()
}
