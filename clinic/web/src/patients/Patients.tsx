import { Button, call, Field, Link, Page, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import type { Line } from './details'
import { People } from './People'

type Found = { patients: Line[]; cursor?: string }

export function Patients() {
  const { t } = useText()
  const [text, setText] = useState('')
  const [found, setFound] = useState<Found & { text: string }>()
  const [error, setError] = useState<{ cause: unknown; retry: () => void }>()
  const [again, setAgain] = useState(0)
  const [adding, setAdding] = useState(false)
  // Ends every request that belongs to an older text, whatever its outcome.
  const current = useRef(new AbortController())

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
        if (!stop.signal.aborted) setError({ cause, retry: () => setAgain((n) => n + 1) })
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
    try {
      const page = await call<Found>('POST', '/api/patients/search', { text: found.text, cursor: found.cursor }, signal)
      if (!signal.aborted) setFound({ ...page, text: found.text, patients: [...found.patients, ...page.patients] })
    } catch (cause) {
      if (!signal.aborted) setError({ cause, retry: more })
    }
    if (!signal.aborted) setAdding(false)
  }

  // Until the answer to this text is there, the rows still belong to an older one.
  const old = found?.text !== text
  const count = found?.patients.length ?? 0
  return (
    <Page title={t('patients.title')} tab={t('patients.title')} actions={<Link className="button main" href="/patients/new">{t('patients.new')}</Link>}>
      <Field label={t('patients.find')} hint={t('patients.hint')} type="search" autoComplete="off" maxLength={200} value={text} onChange={(e) => setText(e.target.value)} />
      <div role="status">
        {old && !error && <p>{t('patients.searching')}</p>}
        {!old && count > 0 && <p>{t(found.cursor ? 'patients.countFirst' : 'patients.count', { count })}</p>}
        {!old && count === 0 && (text.trim()
          ? <><p>{t('patients.noneFound')}</p><p>{t('patients.noneFoundHelp')}</p></>
          : <p>{t('patients.none')}</p>)}
      </div>
      {count > 0 && !(old && error) && <People people={found!.patients} label={t('patients.list')} old={old} />}
      {error && <ProblemNotice error={error.cause} retry={error.retry} />}
      {found?.cursor && !old && !error && <p><Button kind="other" busy={adding} onClick={more}>{t('patients.more')}</Button></p>}
    </Page>
  )
}
