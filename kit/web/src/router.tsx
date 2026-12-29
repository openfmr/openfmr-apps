import { useEffect, useSyncExternalStore, type AnchorHTMLAttributes, type MouseEvent } from 'react'

// Addresses hold ids at most, never names or other patient data: browsers remember them.

const changed = 'openfmr:address'

// The address that is shown. It differs from the browser's only while we ask whether to leave.
let shown = location.pathname
let place = Number(history.state?.place ?? 0) // counts up, to know which way Back or Forward went
history.replaceState({ place }, '')

const questions = new Set<string>()

/** Asks, if a screen has something unsaved. True means that it may close. */
export function mayLeave() {
  const [question] = questions
  return question === undefined || confirm(question)
}

/** While `question` is a text, it is asked before a link, Back, Log out or closing the page loses what was typed. */
export function useUnsaved(question: string | false) {
  useEffect(() => {
    if (!question) return
    const closing = (e: BeforeUnloadEvent) => e.preventDefault()
    questions.add(question)
    addEventListener('beforeunload', closing)
    return () => {
      questions.delete(question)
      removeEventListener('beforeunload', closing)
    }
  }, [question])
}

let returning = false
addEventListener('popstate', () => {
  // An entry that go() didn't make, such as a link to a part of the page, comes after the current one.
  if (history.state?.place === undefined) history.replaceState({ place: place + 1 }, '')
  const next = Number(history.state.place)
  if (returning) {
    // Someone may have pressed Back again meanwhile, so go on until we are there.
    if (next === place) returning = false
    else history.go(place - next)
    return
  }
  if (location.pathname !== shown && next !== place && !mayLeave()) {
    returning = true
    history.go(place - next)
    return
  }
  place = next
  shown = location.pathname
  dispatchEvent(new Event(changed))
})

function subscribe(f: () => void) {
  addEventListener(changed, f)
  return () => removeEventListener(changed, f)
}

export const usePath = () => useSyncExternalStore(subscribe, () => shown)

/** Opens another screen. After saving, use `ask: false`, because nothing is lost then. */
export function go(path: string, { ask = true } = {}) {
  if (ask && !mayLeave()) return
  place += 1
  shown = path
  history.pushState({ place }, '', path)
  dispatchEvent(new Event(changed))
  scrollTo(0, 0)
}

export function Link({ href, onClick, ...rest }: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
  function click(e: MouseEvent<HTMLAnchorElement>) {
    onClick?.(e)
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    go(href)
  }
  return <a href={href} onClick={click} {...rest} />
}

/** Compares an address with a pattern such as `/patients/:id`, and returns its parts, or null. */
export function match(pattern: string, path: string): Record<string, string> | null {
  const wanted = pattern.split('/')
  const got = path.split('/')
  if (wanted.length !== got.length) return null
  const parts: Record<string, string> = {}
  for (const [i, w] of wanted.entries()) {
    if (!w.startsWith(':')) {
      if (w !== got[i]) return null
    } else if (/^[A-Za-z0-9.-]{1,64}$/.test(got[i]!)) parts[w.slice(1)] = got[i]!
    else return null
  }
  return parts
}
