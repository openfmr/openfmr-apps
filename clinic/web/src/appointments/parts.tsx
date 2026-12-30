import { Button, call, Status, useText } from '@openfmr/kit'
import { useRef, useState } from 'react'
import { useSetups } from '../setup/InUse'
import { wordsIn, type Workflow } from '../visits/setup'
import type { Appointment } from './data'
import './moreText'
import { differs, here } from './when'

/** Says so if these are not the times of the clock on this computer, or if nobody chose whose they are. */
export function ZoneNotice({ zone, day }: { zone?: string; day: string }) {
  const { t } = useText()
  if (zone && !differs(zone, day)) return null
  return <p className="hint">{t(zone ? 'appointments.otherZone' : 'appointments.noZone', { zone: zone ?? here })}</p>
}

/** Read is when the list was read, so that the waiting time belongs to the same moment. */
export function StateOf({ of, read }: { of: Appointment; read?: string }) {
  const { t } = useText()
  if (of.state === 'arrived' && of.finished) return <Status>{t('appointments.finished')}</Status>
  if (of.state === 'arrived' && of.arrived && read) {
    const all = Math.max(0, Math.floor((Date.parse(read) - Date.parse(of.arrived)) / 60_000))
    return <Status kind="ok">{all < 60 ? t('appointments.hereMinutes', { minutes: all }) : t('appointments.hereHours', { hours: Math.floor(all / 60), minutes: all % 60 })}</Status>
  }
  return <Status kind={of.state === 'arrived' ? 'ok' : of.state === 'missed' ? 'warn' : 'plain'}>{t(`appointments.state.${of.state}`)}</Status>
}

/** The patient is here: this starts their visit. If the clinic has several kinds of visit, it asks which. */
export function CheckIn({ of, onDone, onError }: { of: Appointment; onDone: (visitId: string) => void; onError: (e: unknown) => void }) {
  const { t, language } = useText()
  const { setups } = useSetups()
  const types = (setups.workflow?.setup as Workflow | undefined)?.types.filter((v) => !v.hidden) ?? []
  const [chosen, setChosen] = useState('')
  const [busy, setBusy] = useState(false)
  const newId = useRef(crypto.randomUUID()) // the same until it works
  const name = of.patient.name || t('patients.noName')
  async function start() {
    setBusy(true)
    try {
      const visit = await call<{ id: string }>('PUT', `/api/visits/${newId.current}`, { patientId: of.patient.id, appointmentId: of.id, type: types.length > 1 ? chosen || types[0]!.id : undefined, language })
      onDone(visit.id)
    } catch (e) {
      onError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      {types.length > 1 && (
        <span className="field">
          <select aria-label={t('appointments.typeOf', { name })} value={chosen || types[0]!.id} onChange={(e) => setChosen(e.target.value)}>
            {types.map((v) => <option key={v.id} value={v.id}>{wordsIn(v.names, language)}</option>)}
          </select>
        </span>
      )}
      <Button kind="other" busy={busy} aria-label={t('appointments.checkInOf', { name })} onClick={start}>{t('appointments.checkIn')}</Button>
    </>
  )
}
