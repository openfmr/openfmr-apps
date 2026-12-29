import { Button, call, formatDateTime, go, Link, Panel, ProblemNotice, Status, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { VisitState } from './rows'
import { hasUnsaved, type VisitRecord } from './draft'

type Line = { id: string; started: string; finished: boolean; unclear?: boolean; diagnoses?: string[] }
type Answer = { visits: Line[]; cursor?: string }

/** The visits of one patient, and the way to start one. The patient's screen shows it. */
export function PatientVisits({ patientId }: { patientId: string }) {
  const { t, language } = useText()
  const [found, setFound] = useState<Answer>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  const [adding, setAdding] = useState(false)
  const [starting, setStarting] = useState(false)
  const [startError, setStartError] = useState<unknown>()
  // The same id until it works, so that trying again never starts a second visit.
  const newId = useRef(crypto.randomUUID())
  const open = useRef(false)
  useEffect(() => {
    open.current = true
    return () => void (open.current = false)
  }, [])
  const address = `/api/patients/${patientId}/visits`

  useEffect(() => {
    const stop = new AbortController()
    call<Answer>('POST', address, {}, stop.signal).then(
      (answer) => { setFound(answer); setError(undefined) },
      (e) => { if (!stop.signal.aborted) setError(e) },
    )
    return () => stop.abort()
  }, [address, again])

  async function more() {
    if (!found?.cursor) return
    setAdding(true)
    try {
      const next = await call<Answer>('POST', address, { cursor: found.cursor })
      setFound({ ...next, visits: [...found.visits, ...next.visits.filter((v) => !found.visits.some((f) => f.id === v.id))] })
      setError(undefined)
    } catch (e) {
      setError(e)
    } finally {
      setAdding(false)
    }
  }

  async function start() {
    setStarting(true)
    setStartError(undefined)
    try {
      const visit = await call<VisitRecord>('PUT', `/api/visits/${newId.current}`, { patientId })
      if (open.current) go(`/visits/${visit.id}`) // not if the user has moved on to another patient
    } catch (e) {
      setStartError(e)
      setStarting(false)
    }
  }

  const unfinished = found?.visits.some((v) => !v.finished && !v.unclear)
  return (
    <Panel title={t('visits.title')} actions={<Button kind={unfinished ? 'other' : 'main'} busy={starting} onClick={start}>{t('visits.start')}</Button>}>
      {startError !== undefined && <ProblemNotice error={startError} retry={start} />}
      {error !== undefined && <ProblemNotice error={error} retry={found ? more : () => setAgain(again + 1)} />}
      {!found && error === undefined && <p role="status">{t('loading')}</p>}
      {found?.visits.length === 0 && <p>{t('visits.none')}</p>}
      {!!found?.visits.length && (
        <table className="table" aria-label={t('visits.title')}>
          <thead><tr><th scope="col">{t('visits.started')}</th><th scope="col">{t('visits.state')}</th><th scope="col">{t('visits.diagnoses')}</th></tr></thead>
          <tbody>
            {found.visits.map((v) => (
              <tr key={v.id}>
                <td><Link href={`/visits/${v.id}`}>{formatDateTime(v.started, language)}</Link></td>
                <td>
                  <VisitState visit={v} />
                  {hasUnsaved(v.id) && <> <Status kind="bad">{t('visits.unsaved')}</Status></>}
                </td>
                <td>{v.diagnoses?.map((d, i) => <div key={i}><bdi>{d}</bdi></div>)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {found?.cursor && <p><Button kind="other" busy={adding} onClick={more}>{t('visits.more')}</Button></p>}
    </Panel>
  )
}
