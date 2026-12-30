import { Button, Field, Panel, ProblemNotice, regional, useText } from '@openfmr/kit'
import { useEffect, useId, useRef, useState } from 'react'
import { useStaff } from '../appointments/data'
import type { AppointmentSetup, ClosedDays, Hours, Span } from './appointments'
import './appointmentsText'

const here = Intl.DateTimeFormat().resolvedOptions().timeZone
const zones = () => [...new Set(['UTC', here, ...((Intl as { supportedValuesOf?: (key: string) => string[] }).supportedValuesOf?.('timeZone') ?? [])])].sort()
/** From the day with which the week begins where this person lives, as places in the setup, where Monday is 0. */
function daysFrom(language: string) {
  const locale = new Intl.Locale(regional(language)) as Intl.Locale & { getWeekInfo?: () => { firstDay: number }; weekInfo?: { firstDay: number } }
  const first = (locale.getWeekInfo?.() ?? locale.weekInfo)?.firstDay ?? 1
  return Array.from({ length: 7 }, (_, i) => (first - 1 + i) % 7)
}
const inOrder = (spans: Span[]) => spans.every((s, i) => s.from && s.to && s.from < s.to && (i === 0 || spans[i - 1]!.to <= s.from))

/** Time zone, opening hours and closed days, for everybody and then for one person after the other. */
export default function AppointmentEditor({ setup, onChange }: { setup: AppointmentSetup; onChange: (setup: AppointmentSetup) => void }) {
  const { t } = useText()
  const { people, error, again } = useStaff()
  const [who, setWho] = useState('')
  const id = useId()
  const own = who ? setup.people?.[who] ?? {} : setup
  const known = Object.keys(setup.people ?? {})
  // Somebody who left still has hours here until they are removed.
  const listed = [...(people?.filter((p) => p.bookable || known.includes(p.id)) ?? []), ...known.filter((k) => !people?.some((p) => p.id === k)).map((k) => ({ id: k, name: k }))]

  function change(part: Partial<Hours>) {
    const next = tidy({ ...own, ...part })
    if (!who) return onChange({ ...setup, ...next, minutes: next.minutes ?? setup.minutes, week: next.week ?? setup.week, closed: next.closed })
    const { [who]: _, ...others } = setup.people ?? {}
    const all = Object.keys(next).length ? { ...others, [who]: next } : others
    const { people: _old, ...rest } = setup
    onChange({ ...rest, ...(Object.keys(all).length && { people: all }) })
  }
  const minutes = own.minutes
  const wrong = minutes !== undefined && (minutes < 5 || minutes > 480)
  return (
    <>
      <Panel title={t('hours.zone')}>
        <div className="field">
          <label htmlFor={`${id}-zone`}>{t('hours.zone')}</label>
          <p id={`${id}-zone-hint`} className="hint">{t('hours.zoneHint')}</p>
          <select id={`${id}-zone`} aria-describedby={`${id}-zone-hint`} value={setup.zone ?? ''} onChange={(e) => { const { zone: _, ...rest } = setup; onChange(e.target.value ? { ...rest, zone: e.target.value } : rest) }}>
            <option value="">{t('hours.noZone')}</option>
            {[...new Set([...zones(), ...(setup.zone ? [setup.zone] : [])])].map((z) => <option key={z}>{z}</option>)}
          </select>
        </div>
        {!setup.zone && <div className="actions"><Button kind="other" onClick={() => { onChange({ ...setup, zone: here }); document.getElementById(`${id}-zone`)?.focus() }}>{t('hours.useHere', { zone: here })}</Button></div>}
      </Panel>
      <Panel title={t('hours.title')}>
        {error !== undefined && <ProblemNotice error={error} retry={again} />}
        <div className="field">
          <label htmlFor={`${id}-who`}>{t('hours.for')}</label>
          <select id={`${id}-who`} value={who} onChange={(e) => setWho(e.target.value)}>
            <option value="">{t('hours.clinic')}</option>
            {listed.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
          {who && <p className="hint">{t('hours.personHint')}</p>}
        </div>
        <div className="row">
          <Field key={who} label={t('hours.minutes')} hint={who ? t('hours.minutesLike', { minutes: setup.minutes }) : undefined} inputMode="numeric" autoComplete="off" maxLength={3} value={minutes ?? ''} error={wrong ? t('hours.minutesWrong') : undefined}
            onChange={(e) => { const n = Number(e.target.value.replace(/\D/g, '')); change({ minutes: n || (who ? undefined : 0) }) }} />
        </div>
        {who && (
          <div className="field options"><label><input type="checkbox" checked={!!own.week} onChange={(e) => change({ week: e.target.checked ? setup.week : undefined })} />{t('hours.ownWeek')}</label></div>
        )}
        {own.week && <Week key={`${who}-week`} week={own.week} onChange={(week) => change({ week })} />}
      </Panel>
      <Closed key={`${who}-closed`} person={!!who} days={own.closed ?? []} onChange={(closed) => change({ closed })} />
    </>
  )
}

function tidy({ minutes, week, closed }: Hours): Hours {
  return { ...(minutes !== undefined && { minutes }), ...(week && { week }), ...(closed?.length && { closed }) }
}

function Week({ week, onChange }: { week: Span[][]; onChange: (week: Span[][]) => void }) {
  const { t, language } = useText()
  const table = useRef<HTMLTableElement>(null)
  const next = useRef('')
  useEffect(() => {
    if (next.current) table.current?.querySelector<HTMLElement>(next.current)?.focus()
    next.current = ''
  }, [week])
  const name = (i: number) => new Intl.DateTimeFormat(language, { weekday: 'long', timeZone: 'UTC' }).format(Date.UTC(2024, 0, 1 + i)) // a Monday
  const set = (i: number, spans: Span[]) => onChange(week.map((d, n) => (n === i ? spans : d)))
  const edit = (i: number, n: number, part: Partial<Span>) => set(i, week[i]!.map((s, m) => (m === n ? { ...s, ...part } : s)))
  function add(i: number) {
    const last = week[i]!.at(-1)?.to
    next.current = `[data-part="${i}-${week[i]!.length}"] input`
    set(i, [...week[i]!, !last ? { from: '08:00', to: '17:00' } : { from: last, to: '24:00' }])
  }
  function remove(i: number, n: number) {
    next.current = `[data-part="${i}-add"]`
    set(i, week[i]!.filter((_, m) => m !== n))
  }
  return (
    <table role="table" className="table field-table" ref={table} aria-label={t('hours.week')}>
      <thead role="rowgroup"><tr role="row"><th role="columnheader" scope="col">{t('hours.weekday')}</th><th role="columnheader" scope="col">{t('hours.open')}</th><th role="columnheader" scope="col">{t('hours.change')}</th></tr></thead>
      <tbody role="rowgroup">
        {daysFrom(language).map((i) => (
          <tr key={i} role="row">
            <th role="rowheader" scope="row">{name(i)}</th>
            <td role="cell">
              <div className="parts">
                {week[i]!.length === 0 && t('hours.closed')}
                {week[i]!.map((s, n) => (
                  <div key={n} className="row" data-part={`${i}-${n}`}>
                    <Field label={t('hours.from')} aria-label={t('hours.fromOf', { day: name(i), number: n + 1 })} type="time" value={s.from} onChange={(e) => edit(i, n, { from: e.target.value })} />
                    {/* A field for a time has no 24:00, only the midnight that comes next. */}
                    <Field label={t('hours.to')} aria-label={t('hours.toOf', { day: name(i), number: n + 1 })} type="time" value={s.to === '24:00' ? '00:00' : s.to} onChange={(e) => edit(i, n, { to: e.target.value === '00:00' ? '24:00' : e.target.value })} />
                    <Button kind="other" aria-label={t('hours.removeOf', { day: name(i), number: n + 1 })} onClick={() => remove(i, n)}>{t('hours.remove')}</Button>
                  </div>
                ))}
                {!inOrder(week[i]!) && <p className="mistake" role="alert">{t('hours.wrongOrder')}</p>}
              </div>
            </td>
            <td role="cell">
              <div className="actions">
                <Button kind="other" data-part={`${i}-add`} disabled={week[i]!.length >= 6 || week[i]!.at(-1)?.to === '24:00'} aria-label={t('hours.addOf', { day: name(i) })} onClick={() => add(i)}>{t('hours.add')}</Button>
                <Button kind="other" aria-label={t('hours.copyOf', { day: name(i) })} onClick={() => onChange(week.map(() => week[i]!))}>{t('hours.copy')}</Button>
              </div>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Closed({ person, days, onChange }: { person: boolean; days: ClosedDays[]; onChange: (days: ClosedDays[]) => void }) {
  const { t } = useText()
  const box = useRef<HTMLDivElement>(null)
  const next = useRef('')
  useEffect(() => {
    if (next.current) box.current?.querySelector<HTMLElement>(next.current)?.focus()
    next.current = ''
  }, [days])
  const edit = (i: number, part: Partial<ClosedDays>) => onChange(days.map((d, n) => {
    if (n !== i) return d
    const { from, to, name } = { ...d, ...part }
    return { from, ...(to && { to }), ...(name && { name }) }
  }))
  return (
    <Panel title={t('hours.closedDays')}>
      <p className="hint">{t(person ? 'hours.closedPerson' : 'hours.closedHint')}</p>
      <div ref={box} className="parts">
        {days.length === 0 && <p>{t('hours.closedNone')}</p>}
        {days.map((d, i) => (
          <div key={i} className="row" role="group" aria-label={t('hours.closedNumber', { number: i + 1 })} data-part={i}>
            <Field label={t('hours.firstDay')} type="date" value={d.from} error={d.from ? undefined : t('hours.dayNeeded')} onChange={(e) => edit(i, { from: e.target.value })} />
            <Field label={t('hours.lastDay')} type="date" min={d.from} value={d.to ?? ''} error={d.to && d.to < d.from ? t('hours.lastWrong') : undefined} onChange={(e) => edit(i, { to: e.target.value })} />
            <Field label={t('hours.closedName')} maxLength={100} autoComplete="off" value={d.name ?? ''} onChange={(e) => edit(i, { name: e.target.value })} />
            <Button kind="other" aria-label={t('hours.removeClosed', { number: i + 1 })} onClick={() => { next.current = '[data-part=add]'; onChange(days.filter((_, n) => n !== i)) }}>{t('hours.remove')}</Button>
          </div>
        ))}
        <div className="actions"><Button kind="other" data-part="add" onClick={() => { next.current = `[data-part="${days.length}"] input`; onChange([...days, { from: '' }]) }}>{t('hours.addClosed')}</Button></div>
      </div>
    </Panel>
  )
}
