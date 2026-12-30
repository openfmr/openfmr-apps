import { Button, call, formatDateTime, go, Link, Panel, Problem, ProblemNotice, Status, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { useSetups } from '../setup/InUse'
import { VisitState } from './rows'
import { hasUnsaved, type VisitRecord } from './draft'
import { wordsIn, type Workflow } from './setup'

type Line = { id: string; started: string; finished: boolean; unclear?: boolean; diagnoses?: string[] }
type Answer = { visits: Line[]; cursor?: string; refused?: string[] }

/** The last one that started comes first. The engine sorts by the end, so it puts all that are not finished before the others. */
const newestFirst = (visits: Line[]) => [...visits].sort((a, b) => Date.parse(b.started) - Date.parse(a.started))

/** The visits of one patient, and the way to start one. The patient's screen shows it. */
export function PatientVisits({ patientId }: { patientId: string }) {
  const { t, language } = useText()
  const [found, setFound] = useState<Answer>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  const [adding, setAdding] = useState(false)
  const [starting, setStarting] = useState(false)
  const [startError, setStartError] = useState<unknown>()
  const { setups, reload } = useSetups()
  const types = (setups.workflow?.setup as Workflow | undefined)?.types.filter((v) => !v.hidden) ?? []
  const [chosen, setChosen] = useState('')
  const type = types.some((v) => v.id === chosen) ? chosen : types[0]?.id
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
      const visit = await call<VisitRecord>('PUT', `/api/visits/${newId.current}`, { patientId, type: types.length > 1 ? type : undefined, language })
      if (open.current) go(`/visits/${visit.id}`) // not if the user has moved on to another patient
    } catch (e) {
      setStartError(e)
      setStarting(false)
      // Someone changed the kinds of visit, or it started as another kind and the answer got lost: then it is in the list.
      if (e instanceof Problem && ['changed_by_someone_else', 'invalid'].includes(e.code)) {
        newId.current = crypto.randomUUID()
        void reload()
        setAgain((n) => n + 1)
      }
    }
  }

  const hidden = found?.refused?.includes('diagnoses')
  const unfinished = found?.visits.some((v) => !v.finished && !v.unclear)
  const startButton = <Button kind={unfinished ? 'other' : 'main'} busy={starting} onClick={start}>{t('visits.start')}</Button>
  return (
    <Panel title={t('visits.title')} actions={types.length < 2 ? startButton : (
      <>
        <span className="field">
          <select aria-label={t('visits.type')} value={type} onChange={(e) => setChosen(e.target.value)}>
            {types.map((v) => <option key={v.id} value={v.id}>{wordsIn(v.names, language)}</option>)}
          </select>
        </span>
        {startButton}
      </>
    )}>
      {startError !== undefined && <ProblemNotice error={startError} retry={start} />}
      {error !== undefined && <ProblemNotice error={error} retry={found ? more : () => setAgain(again + 1)} />}
      {!found && error === undefined && <p role="status">{t('loading')}</p>}
      {found?.visits.length === 0 && <p>{t('visits.none')}</p>}
      {!!found?.visits.length && (
        <table className="table" aria-label={t('visits.title')}>
          <thead><tr><th scope="col">{t('visits.started')}</th><th scope="col">{t('visits.state')}</th>{!hidden && <th scope="col">{t('visits.diagnoses')}</th>}</tr></thead>
          <tbody>
            {newestFirst(found.visits).map((v) => (
              <tr key={v.id}>
                <td><Link href={`/visits/${v.id}`}>{formatDateTime(v.started, language)}</Link></td>
                <td>
                  <VisitState visit={v} />
                  {hasUnsaved(v.id) && <> <Status kind="bad">{t('visits.unsaved')}</Status></>}
                </td>
                {!hidden && <td>{v.diagnoses?.map((d, i) => <div key={i}><bdi>{d}</bdi></div>)}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {found?.cursor && <p><Button kind="other" busy={adding} onClick={more}>{t('visits.more')}</Button></p>}
    </Panel>
  )
}
