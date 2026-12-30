import { Button, useText } from '@openfmr/kit'
import { useEffect, useRef } from 'react'
import type { Appointment } from './data'
import { clock } from './when'

/** Somebody has the time already. It says who, and only a person can decide to book it all the same. */
export function Taken({ by, zone, onAnyway, onOther }: { by: Appointment[]; zone?: string; onAnyway: () => void; onOther: () => void }) {
  const { t, language } = useText()
  const box = useRef<HTMLDivElement>(null)
  const since = useRef(Date.now())
  useEffect(() => box.current?.focus(), [])
  return (
    <div className="notice" role="alert" ref={box} tabIndex={-1}>
      {by.length === 0 ? <p>{t('appointments.takenGone')}</p> : (
        <div>
          <p>{t('appointments.taken')}</p>
          <ul>{by.map((a) => <li key={a.id}><bdi>{a.patient.name || t('patients.noName')}</bdi>, {clock(a.start, language, zone)}, {t('appointments.minutesLong', { minutes: a.minutes })}</li>)}</ul>
        </div>
      )}
      <div className="actions">
        {/* The second half of a double click must not answer a question that has only just appeared. */}
        {by.length > 0 && <Button kind="other" onClick={() => Date.now() - since.current > 700 && onAnyway()}>{t('appointments.anyway')}</Button>}
        <Button kind="other" onClick={onOther}>{t('appointments.chooseOther')}</Button>
      </div>
    </div>
  )
}
