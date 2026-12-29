// Remembers what a person chose for their screen, in this browser. Never patient data.
// Browsers can forbid it; then a choice lasts until the page is closed.

export function recall(name: string): string {
  try {
    return localStorage.getItem(`openfmr.${name}`) ?? ''
  } catch {
    return ''
  }
}

export function remember(name: string, value: string) {
  try {
    if (value) localStorage.setItem(`openfmr.${name}`, value)
    else localStorage.removeItem(`openfmr.${name}`)
  } catch {
    // Forbidden or full.
  }
}
