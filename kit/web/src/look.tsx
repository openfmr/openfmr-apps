import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { call } from './api'

/** What the clinic chose. The colours and sizes come as /theme.css, before anything is shown. */
export type Look = { name: string; logo: string; navigation: 'side' | 'top'; mode: Mode; density: Density }
export type Mode = 'light' | 'dark' | 'system'
export type Density = 'compact' | 'normal' | 'roomy'

/** What one person chose for this browser. Empty means: as the clinic has it. */
type Own = { mode: Mode | ''; density: Density | '' }

const Context = createContext<{ look: Look; own: Own; setOwn: (change: Partial<Own>) => void } | null>(null)
const plain: Look = { name: '', logo: '', navigation: 'side', mode: 'light', density: 'normal' }
const allowed = { mode: ['light', 'dark', 'system'], density: ['compact', 'normal', 'roomy'] }

function remembered<K extends keyof Own>(name: K): Own[K] {
  const value = localStorage.getItem(`openfmr.${name}`) ?? ''
  return (allowed[name].includes(value) ? value : '') as Own[K]
}

function apply(own: Own) {
  for (const name of ['mode', 'density'] as const) {
    if (own[name]) document.documentElement.dataset[name] = own[name]
    else delete document.documentElement.dataset[name]
  }
}

export function LookProvider({ children }: { children: ReactNode }) {
  const [look, setLook] = useState(plain)
  const [own, setAll] = useState<Own>(() => {
    const own = { mode: remembered('mode'), density: remembered('density') }
    apply(own)
    return own
  })
  // Without an answer the app still works, with its plain name.
  useEffect(() => void call<Look>('GET', '/api/look').then(setLook, () => {}), [])
  function setOwn(change: Partial<Own>) {
    const next = { ...own, ...change }
    for (const name of ['mode', 'density'] as const) {
      if (next[name]) localStorage.setItem(`openfmr.${name}`, next[name])
      else localStorage.removeItem(`openfmr.${name}`)
    }
    apply(next)
    setAll(next)
  }
  return <Context value={{ look, own, setOwn }}>{children}</Context>
}

export function useLook() {
  const found = useContext(Context)
  if (!found) throw new Error('LookProvider is missing')
  return found
}
