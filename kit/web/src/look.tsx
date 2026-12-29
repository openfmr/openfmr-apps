import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { call } from './api'
import { recall, remember } from './remember'

/** What the clinic chose. The colours and sizes come as /theme.css, before anything is shown. */
export type Look = { name: string; logo: string; navigation: 'side' | 'top'; mode: Mode; density: Density; /** Changes with /theme.css. */ styles: string }
export type Mode = 'light' | 'dark' | 'system'
export type Density = 'compact' | 'normal' | 'roomy'

/** What one person chose for this browser. Empty means: as the clinic has it. */
type Own = { mode: Mode | ''; density: Density | '' }

const Context = createContext<{ look: Look; own: Own; setOwn: (change: Partial<Own>) => void; refresh: () => Promise<void> } | null>(null)
const plain: Look = { name: '', logo: '', navigation: 'side', mode: 'light', density: 'normal', styles: '' }
const allowed = { mode: ['light', 'dark', 'system'], density: ['compact', 'normal', 'roomy'] }

function remembered<K extends keyof Own>(name: K): Own[K] {
  const value = recall(name)
  return (allowed[name].includes(value) ? value : '') as Own[K]
}

function apply(own: Own) {
  for (const name of ['mode', 'density'] as const) {
    if (own[name]) document.documentElement.dataset[name] = own[name]
    else delete document.documentElement.dataset[name]
  }
}

/** Loads the new styles next to the old ones, which go only when the new ones are there. */
function restyle(id: string) {
  const all = document.querySelectorAll<HTMLLinkElement>('link[href^="/theme.css"]')
  const last = all[all.length - 1]
  if (!last) return
  const next = last.cloneNode() as HTMLLinkElement
  next.href = `/theme.css?${id}`
  next.onload = () => all.forEach((old) => old.remove())
  next.onerror = () => next.remove()
  last.after(next)
}

export function LookProvider({ children }: { children: ReactNode }) {
  const [look, setLook] = useState(plain)
  const [own, setAll] = useState<Own>(() => {
    const own = { mode: remembered('mode'), density: remembered('density') }
    apply(own)
    return own
  })
  const styles = useRef('')
  /** Asks for the clinic's look again, because it can change while the app is open. */
  const refresh = useCallback(async () => {
    try {
      const next = await call<Look>('GET', '/api/look')
      if (styles.current && next.styles !== styles.current) restyle(next.styles)
      styles.current = next.styles
      setLook(next)
    } catch {
      // The app still works with the look that it has, or with its plain name.
    }
  }, [])
  useEffect(() => void refresh(), [refresh])
  function setOwn(change: Partial<Own>) {
    const next = { ...own, ...change }
    remember('mode', next.mode)
    remember('density', next.density)
    apply(next)
    setAll(next)
  }
  return <Context value={{ look, own, setOwn, refresh }}>{children}</Context>
}

/** A font can have only signs instead of letters. A screen inside this uses the usual one, not the clinic's. */
export function UsualFont({ children }: { children: ReactNode }) {
  useLayoutEffect(() => {
    document.documentElement.dataset.usualFont = ''
    return () => void delete document.documentElement.dataset.usualFont
  }, [])
  return children
}

export function useLook() {
  const found = useContext(Context)
  if (!found) throw new Error('LookProvider is missing')
  return found
}
