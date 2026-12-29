import { Button, call, Field, Link, Page, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import type { Line } from './details'
import { refocus } from './focus'
import { People } from './People'

type Found = { patients: Line[]; cursor?: string }

/** The page around the list. */
export function Patients() {
  const { t } = useText()
  return (
    <Page title={t('patients.title')} tab={t('patients.title')} actions={<Link className="button main" href="/patients/new">{t('patients.new')}</Link>}>
      <PatientList />
    </Page>
  )
}

/** Finds patients. It has no title of its own, so that it can stand on other pages too. */
export function PatientList() {
  const { t } = useText()
  const [text, setText] = useState('')
  const [found, setFound] = useState<Found & { text: string }>()
  const [error, setError] = useState<{ cause: unknown; retry: () => void }>()
  const [again, setAgain] = useState(0)
  const [adding, setAdding] = useState(false)
  // Ends every request that belongs to an older text, whatever its outcome.
  const current = useRef(new AbortController())

  // A button may be gone after it was pressed. This says where to go on instead.
  const place = useRef<HTMLDivElement>(null)
  const [next, setNext] = useState<{ on: string }>()
  useEffect(() => {
    if (next) refocus(place.current?.parentElement?.querySelector<HTMLElement>(next.on))
  }, [next])

  useEffect(() => {
    const stop = (current.current = new AbortController())
    setError(undefined)
    setAdding(false)
    // Wait until the typing pauses.
    const timer = setTimeout(async () => {
      try {
        const page = await call<Found>('POST', '/api/patients/search', { text }, stop.signal)
        if (!stop.signal.aborted) setFound({ ...page, text })
      } catch (cause) {
        if (!stop.signal.aborted) setError({ cause, retry: () => { setAgain((n) => n + 1); setNext({ on: 'input' }) } })
      }
    }, text ? 250 : 0)
    return () => {
      clearTimeout(timer)
      stop.abort()
    }
  }, [text, again])

  async function more() {
    if (!found?.cursor) return
    const { signal } = current.current
    setAdding(true)
    setError(undefined)
    setNext({ on: '.more button' })
    try {
      const page = await call<Found>('POST', '/api/patients/search', { text: found.text, cursor: found.cursor }, signal)
      if (signal.aborted) return
      setFound({ ...page, text: found.text, patients: [...found.patients, ...page.patients] })
      setNext({ on: `tbody tr:nth-child(${found.patients.length + 1}) a` })
    } catch (cause) {
      if (signal.aborted) return
      setError({ cause, retry: more })
      setNext({ on: '.notice button' })
    }
    setAdding(false)
  }

  // Until the answer to this text is there, the rows still belong to an older one.
  const old = found?.text !== text
  const count = found?.patients.length ?? 0
  return (
    <>
      <Field label={t('patients.find')} hint={t('patients.hint')} type="search" autoComplete="off" maxLength={200} value={text} onChange={(e) => setText(e.target.value)} />
      <div ref={place} role="status">
        {old && !error && <p>{t('patients.searching')}</p>}
        {!old && count > 0 && <p>{t(found.cursor ? 'patients.countFirst' : 'patients.count', { count })}</p>}
        {!old && count === 0 && (text.trim()
          ? <><p>{t('patients.noneFound')}</p><p>{t('patients.noneFoundHelp')}</p></>
          : <p>{t('patients.none')}</p>)}
      </div>
      {count > 0 && !(old && error) && <People people={found!.patients} label={t('patients.list')} old={old} />}
      {error && <ProblemNotice error={error.cause} retry={error.retry} />}
      {found?.cursor && !old && !error && <p className="more"><Button kind="other" busy={adding} onClick={more}>{t('patients.more')}</Button></p>}
    </>
  )
}
