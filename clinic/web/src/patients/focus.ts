/** Moves the focus on if the button that had it is gone. If it is somewhere already, it stays. */
export function refocus(to: HTMLElement | null | undefined) {
  if (document.activeElement === document.body || !document.activeElement) to?.focus()
}
