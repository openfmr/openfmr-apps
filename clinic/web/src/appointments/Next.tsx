import { call, go, Link, Panel, Problem, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useState } from 'react'
import type { Appointment } from './data'
import { CheckIn, StateOf, ZoneNotice } from './parts'
import { dayAndClock, onTheWall } from './when'

type Answer = { appointments: Appointment[]; more: boolean; zone: string }

/** The next appointments of one patient. Whoever is booked for today can be checked in here. */
export default function Next({ patientId }: { patientId: string }) {
  const { t, language } = useText()
  const [found, setFound] = useState<Answer>()
  const [error, setError] = useState<unknown>()
  const [failed, setFailed] = useState<unknown>()
  const [again, setAgain] = useState(0)
  useEffect(() => {
    const stop = new AbortController()
    setError(undefined)
    call<Answer>('GET', `/api/patients/${patientId}/appointments`, undefined, stop.signal).then(setFound, (e) => stop.signal.aborted || setError(e))
    return () => stop.abort()
  }, [patientId, again])
  const zone = found?.zone || undefined
  const today = onTheWall(Date.now(), zone).day
  if (error instanceof Problem && error.code === 'not_allowed') return <Panel title={t('appointments.nextOnes')}><p>{t('appointments.notAllowed')}</p></Panel>
  return (
    <Panel title={t('appointments.nextOnes')} actions={<Link className="button other" href={`/appointments/new/${patientId}`}>{t('appointments.book')}</Link>}>
      {failed !== undefined && <ProblemNotice error={failed} />}
      {error !== undefined ? <ProblemNotice error={error} retry={() => setAgain(again + 1)} /> : !found ? <p>{t('loading')}</p> : found.appointments.length === 0 ? <p>{t('appointments.nextNone')}</p> : (
        <table className="table" aria-label={t('appointments.nextOnes')}>
          <thead><tr><th scope="col">{t('appointments.time')}</th><th scope="col">{t('appointments.with')}</th><th scope="col">{t('appointments.state')}</th></tr></thead>
          <tbody>
            {found.appointments.map((a) => (
              <tr key={a.id}>
                <td><Link href={`/appointments/${a.id}`}>{dayAndClock(a.start, language, zone)}</Link></td>
                <td><bdi>{a.staff?.name}</bdi></td>
                <td>
                  <div className="actions">
                    <StateOf of={a} />
                    {a.state === 'booked' && onTheWall(a.start, zone).day === today && <CheckIn of={a} onError={setFailed} onDone={(visit) => go(`/visits/${visit}`)} />}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {found?.more && <p>{t('appointments.moreThere')}</p>}
      {!!found?.appointments.length && <ZoneNotice zone={zone} day={today} />}
    </Panel>
  )
}
