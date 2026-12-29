import { useEffect } from 'react'
import type { Details } from './details'

/** What a form knows about one patient. */
export type Draft = {
  id: string
  version?: string // absent while registering
  before: Details // as it was read
  typed: Details
  sent: Details[] // what was sent so far to register, in case an answer got lost
}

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
