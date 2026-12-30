import { Button, call, Choice, Field, go, Link, LongField, Panel, Problem, ProblemNotice, useText, useUnsaved } from '@openfmr/kit'
import { useEffect, useId, useRef, useState } from 'react'
import { readDay, readFree, useStaff, view, type Appointment, type Free } from './data'
import { ZoneNotice } from './parts'
import { Taken } from './Taken'
import { clock, clockWithZone, here, onTheWall } from './when'

const other = 'other'
const has = (e: unknown, code: string) => e instanceof Problem && e.code === code

/** Books a patient, or moves an appointment if there is one. Without a patient it says that one is missing. */
export function TimeForm({ patientId, of, zone: known, needPatient, started }: { patientId?: string; of?: Appointment; zone?: string; needPatient?: () => void; started?: boolean }) {
  const { t, language } = useText()
  const { people, error: staffError, again: staffAgain } = useStaff()
  const [newId] = useState(() => crypto.randomUUID()) // the same until it works, so that trying again never books twice
  const [before] = useState(() => ({ staffId: of?.staff?.id ?? view.staffId, day: of ? onTheWall(of.start, known).day : view.day, minutes: (of && String(of.minutes)) as string | undefined, // while nobody typed any, as long as usual
    pick: of?.start ?? '', time: '', reason: of?.reason ?? '' }))
  const [typed, setTyped] = useState(before)
  const [second, setSecond] = useState<'first' | 'second' | ''>('')
  const [free, setFree] = useState<Free & { of: string }>()
  const [freeError, setFreeError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  const [error, setError] = useState<unknown>()
  const [taken, setTaken] = useState<Appointment[]>()
  const [accepted, setAccepted] = useState<string[]>([])
  const [asked, setAsked] = useState(false)
  const [busy, setBusy] = useState(false)
  const box = useRef<HTMLFormElement>(null)
  const id = useId()
  const [focus, setFocus] = useState<{ on: string }>()
  useEffect(() => {
    if (focus) box.current?.querySelector<HTMLElement>(focus.on)?.focus()
  }, [focus])
  const { staffId, day, minutes, pick, time, reason } = typed
  useUnsaved(!busy && (started || !!pick !== !!before.pick || (['staffId', 'day', 'minutes', 'pick', 'time', 'reason'] as const).some((k) => typed[k] !== before[k] && (k === 'reason' || k === 'pick' || k === 'time' || !!of))) && t('appointments.leave'))

  function set(change: Partial<typeof typed>) {
    setTyped((now) => ({ ...now, ...change }))
    setError(undefined)
    setTaken(undefined)
    setAccepted([]) // they were accepted for another time
    if (!('reason' in change)) setSecond('')
  }

  const length = minutes === undefined ? 0 : Number(minutes) // the server knows what 0 is for this person
  const wrongLength = minutes !== undefined && !(Number.isInteger(length) && length >= 1 && length <= 480)
  const question = `${staffId} ${day} ${length}`
  useEffect(() => {
    if (!staffId || wrongLength) return
    const stop = new AbortController()
    setFreeError(undefined)
    const timer = setTimeout(() => {
      readFree(day, staffId, length, of?.id ?? '', stop.signal).then(
        (a) => setFree({ ...a, of: question }),
        (e) => stop.signal.aborted || setFreeError(e),
      )
    }, 200)
    return () => {
      clearTimeout(timer)
      stop.abort()
    }
  }, [question, wrongLength, again])

  const now = free?.of === question ? free : undefined
  const zone = free ? free.zone : known
  const date = day || free?.day || ''
  const wanted = minutes ?? (now ? String(now.minutes) : '')
  // The time that it has already is one of the choices, although it is not free.
  const own = of && staffId === of.staff?.id && date === onTheWall(of.start, zone).day ? [of.start] : []
  const times = [...new Map([...(now?.times ?? []), ...own].map((at) => [Date.parse(at), at])).values()].sort((a, b) => Date.parse(a) - Date.parse(b))
  const label = (at: string) => {
    const short = clock(at, language, zone)
    return times.some((o) => o !== at && clock(o, language, zone) === short) ? clockWithZone(at, language, zone) : short
  }
  const picked = times.find((at) => Date.parse(at) === Date.parse(pick)) ?? (pick === other ? other : '')
  const wall = picked === other ? time : picked && onTheWall(picked, zone).time
  const present = onTheWall(Date.now(), zone)
  const over = !!wall && (date < present.day || (date === present.day && wall < present.time))
  const outside = picked === other && !!time && !!now && !now.open.some((s) => time >= s.from && time < s.to)
  const startCode = error instanceof Problem ? error.fields.find((f) => f.name === 'start')?.code : undefined

  async function send(despite: string[]) {
    if (busy) return
    setAsked(true)
    setError(undefined)
    setTaken(undefined)
    if (!patientId) return needPatient?.()
    if (!staffId) return setFocus({ on: 'select' })
    if (wrongLength) return setFocus({ on: '[inputmode=numeric]' })
    if (!picked || (picked === other && !time)) return setFocus({ on: picked === other ? '[type=time]' : '[type=radio]' })
    setBusy(true)
    const at = of?.id ?? newId
    try {
      await call('PUT', `/api/appointments/${at}`, {
        patientId, staffId, minutes: length, reason, version: of?.version ?? '', despite, zone: here,
        start: picked === other ? `${date}T${time}` : picked, ...(second && { second: second === 'second' }),
      })
      view.day = date
      if (view.staffId !== staffId) view.staffId = ''
      go('/appointments', { ask: false })
    } catch (e) {
      if (has(e, 'time_taken')) {
        const ids = (e as Problem).fields.map((f) => f.name)
        const { appointments } = await readDay(date, staffId).catch(() => ({ appointments: [] as Appointment[] }))
        setTaken(appointments.filter((a) => ids.includes(a.id)))
        setAccepted([...despite, ...ids])
      } else {
        setError(e)
      }
      setBusy(false)
    }
  }
  function chooseOther() {
    set({ pick: '', time: '' })
    setAgain(again + 1)
    setFocus({ on: '[type=radio]' })
  }

  const bookable = people?.filter((p) => p.bookable || p.id === of?.staff?.id)
  if (staffError !== undefined) return <ProblemNotice error={staffError} retry={staffAgain} />
  if (!bookable) return <p role="status">{t('loading')}</p>
  const title = t(of ? 'appointments.move' : 'appointments.when')
  if (bookable.length === 0) return <Panel title={title}><p>{t('appointments.nobody')}</p></Panel>
  return (
    <Panel title={title}>
      <form ref={box} className="form" noValidate autoComplete="off" onSubmit={(e) => { e.preventDefault(); void send([]) }}>
        <div className="field">
          <label htmlFor={`${id}-staff`}>{t('appointments.with')}</label>
          <select id={`${id}-staff`} value={bookable.some((p) => p.id === staffId) ? staffId : ''} aria-required aria-invalid={asked && !staffId ? true : undefined} aria-describedby={asked && !staffId ? `${id}-staff-error` : undefined} onChange={(e) => set({ staffId: e.target.value, ...(picked !== other && { pick: '' }) })}>
            <option value="">{t('appointments.chooseStaff')}</option>
            {bookable.map((p) => <option key={p.id} value={p.id}>{p.name || t('patients.noName')}</option>)}
          </select>
          {asked && !staffId && <p id={`${id}-staff-error`} className="mistake">{t('appointments.staffNeeded')}</p>}
        </div>
        <Field label={t('appointments.day')} type="date" value={date} onChange={(e) => e.target.value && set({ day: e.target.value, ...(picked !== other && { pick: '' }) })} />
        <Field label={t('appointments.minutes')} inputMode="numeric" maxLength={3} value={wanted} error={wrongLength ? t('appointments.minutesNeeded') : undefined} onChange={(e) => set({ minutes: e.target.value })} />
        {staffId && (
          <div className="wide parts">
            {freeError !== undefined && <ProblemNotice error={freeError} retry={() => setAgain(again + 1)} />}
            {!now && freeError === undefined && !wrongLength && <p role="status">{t('loading')}</p>}
            {now?.closed && <p>{now.closed.name ? t('appointments.closedFor', { name: now.closed.name }) : t('appointments.closed')}</p>}
            {now && times.length === 0 && <p>{t('appointments.noFree')}</p>}
            {(now || pick) && (
              <Choice label={t('appointments.freeTimes')} required value={picked} error={asked && !picked ? t('appointments.timeNeeded') : undefined}
                options={[...times.map((at) => ({ value: at, label: label(at) })), { value: other, label: t('appointments.anotherTime') }]} onChange={(v) => set({ pick: v })} />
            )}
            {picked === other && <div className="row"><Field label={t('appointments.typeTime')} type="time" value={time} error={asked && !time ? t('appointments.timeNeeded') : undefined} onChange={(e) => set({ time: e.target.value })} /></div>}
            {startCode === 'left_out' && <p className="mistake" role="alert">{t('appointments.leftOut')}</p>}
            {(startCode === 'twice' || second) && <Choice label={t('appointments.twice')} value={second} options={[{ value: 'first', label: t('appointments.firstOne') }, { value: 'second', label: t('appointments.secondOne') }]} onChange={setSecond} />}
            {outside && <p className="hint">{t('appointments.outside')}</p>}
            {over && <p className="hint">{t('appointments.past')}</p>}
            {date && now && <ZoneNotice zone={zone} day={date} />}
          </div>
        )}
        <div className="wide"><LongField label={t('appointments.reason')} rows={2} maxLength={500} value={reason} onChange={(e) => set({ reason: e.target.value })} /></div>
        {taken && <Taken by={taken} zone={zone} onAnyway={() => void send(accepted)} onOther={chooseOther} />}
        {error !== undefined && startCode !== 'left_out' && startCode !== 'twice' && (!of && has(error, 'changed_by_someone_else')
          ? <div className="notice" role="alert"><p>{t('appointments.savedBefore')}</p><Link className="button other" href={`/appointments/${newId}`}>{t('appointments.look')}</Link></div>
          : <ProblemNotice error={error} />)}
        <div className="actions">
          <Button type="submit" busy={busy}>{t(of ? 'appointments.save' : 'appointments.book')}</Button>
          <Link className="button other" href="/appointments">{t('patients.cancel')}</Link>
        </div>
      </form>
    </Panel>
  )
}
