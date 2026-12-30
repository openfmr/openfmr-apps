import { Button, call, Field, formatDate, Page, Panel, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { read, type Line } from '../patients/details'
import { WithForm } from '../patients'
import { Register } from '../patients/NewPatient'
import { States } from '../patients/People'
import './moreText'
import { TimeForm } from './TimeForm'

/** Books an appointment: who comes, with whom, and when. What was typed for one part stays while the other changes. */
export default function Book({ patientId }: { patientId?: string }) {
  const { t, language } = useText()
  const [id, setId] = useState(patientId)
  const [patient, setPatient] = useState<Line>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  const [adding, setAdding] = useState(false)
  const [missing, setMissing] = useState(0)
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!id || patient?.id === id) return
    const stop = new AbortController()
    setError(undefined)
    read(id, stop.signal).then(setPatient, (e) => stop.signal.aborted || setError(e))
    return () => stop.abort()
  }, [id, again])
  useEffect(() => {
    if (missing) box.current?.querySelector<HTMLElement>('input')?.focus()
  }, [missing])
  function choose(next?: string, line?: Line) {
    setPatient(line)
    setId(next)
    setAdding(false)
    setTimeout(() => box.current?.focus()) // the button that was pressed is gone
  }
  return (
    <Page title={t('appointments.book')} tab={t('appointments.book')} back={{ href: '/appointments', label: t('appointments.title') }}>
      <div ref={box} tabIndex={-1} className="parts">
        {adding ? <WithForm>{(form) => <Register {...form} done={(made) => choose(made)} />}</WithForm> : (
          <Panel title={t('appointments.patient')} actions={id && <Button kind="other" onClick={() => choose()}>{t('appointments.otherPatient')}</Button>}>
            {error !== undefined ? <ProblemNotice error={error} retry={() => setAgain(again + 1)} />
              : id ? (patient ? <p><bdi>{patient.name || t('patients.noName')}</bdi>{patient.birthDate && <>, {formatDate(patient.birthDate, language)}</>}<States of={patient} /></p> : <p role="status">{t('loading')}</p>)
              : <Find mistake={missing > 0} onChoose={(p) => choose(p.id, p)} onNew={() => setAdding(true)} />}
          </Panel>
        )}
      </div>
      <TimeForm patientId={patient?.id} started={!!id && !patientId} needPatient={() => setMissing(missing + 1)} />
    </Page>
  )
}

function Find({ mistake, onChoose, onNew }: { mistake: boolean; onChoose: (p: Line) => void; onNew: () => void }) {
  const { t, language } = useText()
  const [text, setText] = useState('')
  const [found, setFound] = useState<{ patients: Line[]; cursor?: string; text: string }>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  useEffect(() => {
    if (!text.trim()) return
    const stop = new AbortController()
    setError(undefined)
    const timer = setTimeout(() => {
      call<{ patients: Line[]; cursor?: string }>('POST', '/api/patients/search', { text }, stop.signal).then((a) => setFound({ ...a, text }), (e) => stop.signal.aborted || setError(e))
    }, 250)
    return () => {
      clearTimeout(timer)
      stop.abort()
    }
  }, [text, again])
  const now = text.trim() && found?.text === text ? found : undefined
  return (
    <>
      <Field label={t('patients.find')} hint={t('patients.hint')} type="search" autoComplete="off" maxLength={200} value={text} error={mistake ? t('appointments.patientNeeded') : undefined} onChange={(e) => setText(e.target.value)} />
      <div role="status">
        {text.trim() && !now && error === undefined && <p>{t('patients.searching')}</p>}
        {now && <p>{now.patients.length ? t(now.cursor ? 'patients.countFirst' : 'patients.count', { count: now.patients.length }) : t('patients.noneFound')}</p>}
      </div>
      {error !== undefined && <ProblemNotice error={error} retry={() => setAgain(again + 1)} />}
      {now && now.patients.length > 0 && (
        <table className="table" aria-label={t('patients.list')}>
          <thead><tr><th scope="col">{t('patients.name')}</th><th scope="col">{t('patients.birthDate')}</th><th scope="col"><span className="hidden">{t('appointments.choosePatient')}</span></th></tr></thead>
          <tbody>
            {now.patients.map((p) => {
              const name = p.name || t('patients.noName')
              return (
                <tr key={p.id}>
                  <td><bdi>{name}</bdi><States of={p} /></td>
                  <td>{p.birthDate && formatDate(p.birthDate, language)}</td>
                  <td><Button kind="other" aria-label={t('appointments.choosePatientOf', { name })} onClick={() => onChoose(p)}>{t('appointments.choosePatient')}</Button></td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
      <div className="actions"><Button kind="other" onClick={onNew}>{t('appointments.newPatient')}</Button></div>
    </>
  )
}
