import { useEffect } from 'react'
import type { Details } from './details'

/** Everything a form needs to go on where it stopped. */
export type Draft = {
  id: string
  version?: string // absent while registering
  before: Details // as it was read
  typed: Details
  sent: Details[] // what was sent so far to register, in case an answer got lost
}

// When the login ends, the app replaces the form by the login. What was typed waits here, in
// the memory of this page only, and not for long, because someone else may use the computer.
const minutes = 10
let kept: { place: string; draft: Draft } | undefined
let timer = 0

export function keep(place: string, draft: Draft) {
  kept = { place, draft }
  clearTimeout(timer)
  timer = window.setTimeout(() => (kept = undefined), minutes * 60_000)
}

export const keptFor = (place: string) => (kept?.place === place ? kept.draft : undefined)
export const forget = () => void (kept = undefined)

/** Asks before a link or closing the page throws away what was typed. */
export function useLeaveWarning(unsaved: boolean, question: string) {
  useEffect(() => {
    if (!unsaved) return
    const closing = (e: BeforeUnloadEvent) => e.preventDefault()
    const click = (e: MouseEvent) => {
      const link = (e.target as Element).closest?.('a[href]')
      if (!link || link.getAttribute('target') === '_blank' || link.getAttribute('href')!.startsWith('#')) return
      if (e.metaKey || e.ctrlKey || e.shiftKey || confirm(question)) return
      e.preventDefault()
      e.stopPropagation()
    }
    addEventListener('beforeunload', closing)
    document.addEventListener('click', click, true)
    return () => {
      removeEventListener('beforeunload', closing)
      document.removeEventListener('click', click, true)
    }
  }, [unsaved, question])
}
