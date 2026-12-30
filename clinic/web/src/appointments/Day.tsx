import { Button, Field, Link, Page, ProblemNotice, useText } from '@openfmr/kit'
import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { States } from '../patients/People'
import { may } from '../rights'
import { readDay, useStaff, view, type DayAnswer } from './data'
import { CheckIn, StateOf, ZoneNotice } from './parts'
import { clock, longDay, nextDay } from './when'

const minute = 60_000

/** All appointments of a day, for one person or everybody. */
export default function Day({ rights }: { rights?: string }) {
  const { t, language } = useText()
  const { people } = useStaff()
  const [day, setDay] = useState(view.day) // empty means today, whatever day that is by then
  const [staffId, setStaffId] = useState(view.staffId)
  const [found, setFound] = useState<DayAnswer & { of: string }>()
  const [error, setError] = useState<unknown>()
  const [failed, setFailed] = useState<unknown>() // of a check-in
  const [done, setDone] = useState('')
  const [again, setAgain] = useState(0)
  const asked = useRef(0)
  const list = useRef<HTMLDivElement>(null)
  const id = useId()
  Object.assign(view, { day, staffId })
  const of = `${day} ${staffId}`

  useEffect(() => {
    const stop = new AbortController()
    asked.current = Date.now()
    setError(undefined)
    readDay(day, staffId, stop.signal).then((a) => setFound({ ...a, of }), (e) => stop.signal.aborted || setError(e))
    return () => stop.abort()
  }, [day, staffId, of, again])
  // Not on a clock, because then a login would never end on a computer that nobody uses.
  useEffect(() => {
    const back = () => {
      if (document.visibilityState === 'visible' && Date.now() - asked.current > minute) setAgain((n) => n + 1)
    }
    document.addEventListener('visibilitychange', back)
    return () => document.removeEventListener('visibilitychange', back)
  }, [])
  const show = useCallback((next: string) => { setDay(next); setDone(''); setFailed(undefined) }, [])

  const now = found?.of === of ? found : undefined // not the rows of another day under this one's name
  const shown = day || now?.day || found?.today || ''
  const mayBook = may(rights, 'cu', 'Appointment')
  const bookable = people?.filter((p) => p.bookable || p.id === staffId) ?? []
  const mayCheckIn = mayBook && may(rights, 'cu', 'Encounter') && now?.day === now?.today
  return (
    <Page title={t('appointments.title')} tab={t('appointments.title')} actions={mayBook && <Link className="button main" href="/appointments/new">{t('appointments.book')}</Link>}>
      <div className="row">
        <Button kind="other" disabled={!shown} onClick={() => show(nextDay(shown, -1))}>{t('appointments.previous')}</Button>
        <Field label={t('appointments.day')} type="date" value={shown} onChange={(e) => e.target.value && show(e.target.value)} />
        <Button kind="other" disabled={!shown} onClick={() => show(nextDay(shown, 1))}>{t('appointments.next')}</Button>
        <Button kind="other" onClick={() => show('')}>{t('appointments.today')}</Button>
        <div className="field">
          <label htmlFor={`${id}-staff`}>{t('appointments.with')}</label>
          <select id={`${id}-staff`} value={staffId} onChange={(e) => setStaffId(e.target.value)}>
            <option value="">{t('appointments.everybody')}</option>
            {bookable.map((p) => <option key={p.id} value={p.id}>{p.name || t('patients.noName')}</option>)}
          </select>
        </div>
      </div>
      {failed !== undefined && <ProblemNotice error={failed} retry={() => { setFailed(undefined); setAgain(again + 1) }} />}
      <div ref={list} tabIndex={-1} role="status">
        {done && <p>{done}</p>}
        {!now && error === undefined && <p>{t('loading')}</p>}
        {now && (
          <>
            <h2>{longDay(now.day, language)}</h2>
            {now.closed && <p>{now.closed.name ? t('appointments.closedFor', { name: now.closed.name }) : t('appointments.closed')}</p>}
            <p>{now.appointments.length ? t('appointments.count', { count: now.appointments.length }) : t('appointments.none')}</p>
          </>
        )}
      </div>
      {error !== undefined && <ProblemNotice error={error} retry={() => setAgain(again + 1)} />}
      {now && now.appointments.length > 0 && (
        <table role="table" className="table field-table" aria-label={t('appointments.title')}>
          <thead role="rowgroup">
            <tr role="row">
              {['patient', 'time', 'with', 'reason', 'state', 'action'].map((k) => <th key={k} role="columnheader" scope="col">{t(`appointments.${k}`)}</th>)}
            </tr>
          </thead>
          <tbody role="rowgroup">
            {now.appointments.map((a) => (
              <tr key={a.id} role="row">
                <th role="rowheader" scope="row"><Link href={`/appointments/${a.id}`}><bdi>{a.patient.name || t('patients.noName')}</bdi></Link><States of={a.patient} /></th>
                <td role="cell">{clock(a.start, language, now.zone)} <span className="hint">{t('appointments.minutesLong', { minutes: a.minutes })}</span></td>
                <td role="cell"><bdi>{a.staff?.name}</bdi></td>
                <td role="cell"><bdi>{a.reason}</bdi></td>
                <td role="cell"><StateOf of={a} read={now.day === now.today ? now.read : undefined} /></td>
                <td role="cell">
                  <div className="actions">
                    {a.state === 'booked' && mayCheckIn && (
                      <CheckIn of={a} onError={setFailed} onDone={() => { setFailed(undefined); setDone(t('appointments.checkedIn', { name: a.patient.name || t('patients.noName') })); setAgain(again + 1); list.current?.focus() }} />
                    )}
                    {a.visitId && <Link href={`/visits/${a.visitId}`}>{t('appointments.openVisit')}</Link>}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {now && (
        <div className="row">
          <Button kind="other" onClick={() => setAgain(again + 1)}>{t('appointments.again')}</Button>
          <p className="hint">{t('appointments.asOf', { time: clock(now.read, language, now.zone) })}</p>
        </div>
      )}
      {now && <ZoneNotice zone={now.zone} day={now.day} />}
    </Page>
  )
}
