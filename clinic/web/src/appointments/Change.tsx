import { Button, go, Link, LongField, Page, Panel, Problem, ProblemNotice, useText } from '@openfmr/kit'
import { useCallback, useEffect, useRef, useState } from 'react'
import { States } from '../patients/People'
import { may } from '../rights'
import { readDay, readOne, setState, type Appointment, type State } from './data'
import { CheckIn, StateOf, ZoneNotice } from './parts'
import { Taken } from './Taken'
import { TimeForm } from './TimeForm'
import { dayAndClock, onTheWall } from './when'

/** One appointment: what is known about it, and everything that can be changed. */
export default function Change({ id, rights }: { id: string; rights?: string }) {
  const { t, language } = useText()
  const [one, setOne] = useState<Appointment & { zone?: string }>()
  const [error, setError] = useState<unknown>()
  const [failed, setFailed] = useState<unknown>()
  const [cancelling, setCancelling] = useState(false)
  const [reason, setReason] = useState('')
  const [asked, setAsked] = useState(false)
  const [busy, setBusy] = useState(false)
  const [taken, setTaken] = useState<{ by: Appointment[]; ids: string[] }>()
  const facts = useRef<HTMLDivElement>(null)
  const open = useCallback(() => {
    setError(undefined)
    setFailed(undefined)
    readOne(id).then(setOne, setError)
  }, [id])
  useEffect(open, [open])

  async function change(state: State, despite: string[] = []) {
    setAsked(true)
    if (state === 'cancelled' && !reason.trim()) return
    setBusy(true)
    setFailed(undefined)
    setTaken(undefined)
    try {
      setOne(await setState(one!, state, reason, despite))
      setCancelling(false)
      setReason('')
      setAsked(false)
      facts.current?.focus()
    } catch (e) {
      if (e instanceof Problem && e.code === 'time_taken') {
        const ids = e.fields.map((f) => f.name)
        const { appointments } = await readDay(onTheWall(one!.start, one!.zone).day, one!.staff?.id ?? '').catch(() => ({ appointments: [] as Appointment[] }))
        setTaken({ by: appointments.filter((a) => ids.includes(a.id)), ids: [...despite, ...ids] })
      } else setFailed(e)
    } finally {
      setBusy(false)
    }
  }

  const back = { href: '/appointments', label: t('appointments.title') }
  const title = t('appointments.one')
  if (!one) return <Page title={title} tab={title} back={back}>{error !== undefined ? <ProblemNotice error={error} retry={open} /> : <p role="status">{t('loading')}</p>}</Page>
  const mayChange = may(rights, 'u', 'Appointment')
  return (
    <Page title={title} tab={title} back={back} actions={mayChange && one.state === 'booked' && may(rights, 'cu', 'Encounter') && <CheckIn of={one} onError={setFailed} onDone={(visit) => go(`/visits/${visit}`)} />}>
      {failed !== undefined && <ProblemNotice error={failed} retry={failed instanceof Problem && failed.code === 'changed_by_someone_else' ? open : undefined} />}
      {taken && <Taken by={taken.by} zone={one.zone} onAnyway={() => void change('booked', taken.ids)} onOther={() => { setTaken(undefined); facts.current?.focus() }} />}
      <div ref={facts} tabIndex={-1}>
        <Panel title={t('appointments.one')} actions={mayChange && !cancelling && one.state !== 'arrived' && (
          <>
            {one.state === 'booked' ? <Button kind="other" busy={busy} onClick={() => void change('missed')}>{t('appointments.missedButton')}</Button>
              : <Button kind="other" busy={busy} onClick={() => void change('booked')}>{t('appointments.putBack')}</Button>}
            {one.state !== 'cancelled' && <Button kind="other" onClick={() => setCancelling(true)}>{t('appointments.cancel')}</Button>}
          </>
        )}>
          <dl className="facts">
            <div><dt>{t('appointments.patient')}</dt><dd><Link href={`/patients/${one.patient.id}`}><bdi>{one.patient.name || t('patients.noName')}</bdi></Link><States of={one.patient} /></dd></div>
            <div><dt>{t('appointments.time')}</dt><dd>{dayAndClock(one.start, language, one.zone)}, {t('appointments.minutesLong', { minutes: one.minutes })}</dd></div>
            <div><dt>{t('appointments.with')}</dt><dd><bdi>{one.staff?.name}</bdi></dd></div>
            {one.reason && <div><dt>{t('appointments.reason')}</dt><dd><bdi>{one.reason}</bdi></dd></div>}
            <div><dt>{t('appointments.state')}</dt><dd><span role="status"><StateOf of={one} />{one.cancelReason && <>: <bdi>{one.cancelReason}</bdi></>}</span></dd></div>
          </dl>
          {one.visitId && <p><Link href={`/visits/${one.visitId}`}>{t('appointments.openVisit')}</Link></p>}
          {cancelling && (
            <form className="form" noValidate onSubmit={(e) => { e.preventDefault(); void change('cancelled') }}>
              <div className="wide"><LongField label={t('appointments.cancelReason')} rows={2} maxLength={500} autoFocus aria-required value={reason} error={asked && !reason.trim() ? t('appointments.cancelReasonNeeded') : undefined} onChange={(e) => setReason(e.target.value)} /></div>
              <div className="actions">
                <Button type="submit" busy={busy}>{t('appointments.cancelNow')}</Button>
                <Button kind="other" onClick={() => { setCancelling(false); setAsked(false); facts.current?.focus() }}>{t('appointments.goBack')}</Button>
              </div>
            </form>
          )}
          <ZoneNotice zone={one.zone} day={onTheWall(one.start, one.zone).day} />
        </Panel>
      </div>
      {mayChange && one.state === 'booked' && !cancelling && <TimeForm key={one.version} of={one} zone={one.zone} patientId={one.patient.id} />}
    </Page>
  )
}
