import { Button, formatDateTime, Problem, Status, useText } from '@openfmr/kit'
import { useEffect, useId, useRef, type FocusEvent, type KeyboardEvent } from 'react'
import { contentOf, type Draft, type Part, type Row } from './draft'
import type { Setup } from './setup'
import { unitsOf, vitalIn } from './vitals'
import { hasLower } from './values'

/** Whether a visit is finished. Another program may have left that open. */
export function VisitState({ visit }: { visit: { finished: boolean; unclear?: boolean } }) {
  const { t } = useText()
  if (visit.unclear) return <Status>{t('visits.unclear')}</Status>
  return visit.finished ? <Status>{t('visits.finished')}</Status> : <Status kind="warn">{t('visits.unfinished')}</Status>
}

export function useUnitName() {
  const { t, has } = useText()
  return (code: string, label: string) => (has(`visits.unit.${code}`) ? t(`visits.unit.${code}`) : label)
}

type Measured = Pick<Part, 'vital' | 'value' | 'lowerValue' | 'unit' | 'shown' | 'unitMissing'>

/** A value and its unit in words. A unit that we don't know is shown as it was recorded. */
function useAmount(setup: Setup) {
  const { t } = useText()
  const unitName = useUnitName()
  return (of: Measured) => {
    if (of.shown) return { value: of.shown, unit: of.unitMissing ? t('visits.unitMissing') : '' }
    const unit = unitsOf(vitalIn(setup.vitals, of.vital!), of.unit!).find((u) => u.code === of.unit)?.label ?? of.unit!
    return { value: [of.value, of.lowerValue].filter(Boolean).join(' / '), unit: unitName(of.unit!, unit) }
  }
}

/** A value with its unit. The numbers go from left to right in every language. */
export function Amount({ setup, of }: { setup: Setup; of: Measured }) {
  const { value, unit } = useAmount(setup)(of)
  return <><bdi dir="ltr">{value}</bdi>{unit && <> <bdi>{unit}</bdi></>}</>
}

/** The name of a vital sign. If it was recorded more than once, the time tells them apart. */
export function useVitalName(draft: Draft) {
  const { t, language } = useText()
  return (row: Row) => {
    const name = t(vitalIn(draft.setup.vitals, row.vital!).label)
    const twice = draft.rows.filter((r) => r.vital === row.vital && r.saved).length > 1
    return { name, time: twice && row.saved?.recorded ? formatDateTime(row.saved.recorded, language) : undefined }
  }
}

/** Buttons that disappear after they are used hand the focus on, so that it is never lost. */
export const focusTitle = () => document.querySelector('h1')?.focus()

/** One vital sign: its name, value, unit and whether it is saved. */
export function VitalRow({ draft, row }: { draft: Draft; row: Row }) {
  const { t } = useText()
  const id = useId()
  const box = useRef<HTMLInputElement>(null)
  const vital = vitalIn(draft.setup.vitals, row.vital!)
  const { name: label, time } = useVitalName(draft)(row)
  const name = [label, time].filter(Boolean).join(' ')
  const units = unitsOf(vital, row.typed.unit)
  const unitName = useUnitName()
  const message = useMessage(draft, row)
  const typing = {
    inputMode: 'decimal' as const,
    autoComplete: 'off',
    maxLength: 20,
    onKeyDown: (e: KeyboardEvent) => { if (e.key === 'Enter') void draft.save(row) },
    'aria-invalid': message?.kind === 'mistake' || undefined,
    'aria-describedby': message ? `${id}-message` : undefined,
  }
  const when = time && <> <span className="hint">{time}</span></>
  if (row.saved?.shown && !message) {
    return <tr><th scope="row">{label}{when}</th><td><Amount setup={draft.setup} of={row.saved} /></td><td><RowState draft={draft} row={row} name={name} /></td></tr>
  }
  return (
    <>
      <tr onBlur={(e) => leaving(e) && void draft.save(row)}>
        <th scope="row">
          {hasLower(vital) ? <>{label}{when} <bdi dir="ltr" className="hint">(<bdi>{t('visits.upperShort')}</bdi> / <bdi>{t('visits.lowerShort')}</bdi>)</bdi></> : <label htmlFor={id}>{label}{when}</label>}
        </th>
        <td>
          <div className="field visit-pair">
            {/* 120 / 80 has the same order in every language, like where it is only shown. */}
            <span className="visit-numbers" dir={hasLower(vital) ? 'ltr' : undefined}>
              <input id={id} ref={box} size={6} value={row.typed.value} onChange={(e) => draft.type(row, { value: e.target.value })} aria-label={hasLower(vital) ? t('visits.upper', { name }) : undefined} {...typing} />
              {hasLower(vital) && <><span aria-hidden="true">/</span><input size={6} value={row.typed.lowerValue} onChange={(e) => draft.type(row, { lowerValue: e.target.value })} aria-label={t('visits.lower', { name })} {...typing} /></>}
            </span>
            {units.length > 1 ? (
              <select value={row.typed.unit} onChange={(e) => draft.type(row, { unit: e.target.value })} aria-label={t('visits.unitOf', { name })}>
                {units.map((u) => <option key={u.code} value={u.code}>{`\u2068${unitName(u.code, u.label)}\u2069`}</option>)}
              </select>
            ) : units.map((u) => <span key={u.code} className="visit-unit"><bdi>{unitName(u.code, u.label)}</bdi></span>)}
          </div>
        </td>
        <td><RowState draft={draft} row={row} name={name} /></td>
      </tr>
      {message && <tr><td colSpan={3}><Message id={`${id}-message`} draft={draft} row={row} name={name} message={message} focus={() => box.current?.focus()} /></td></tr>}
    </>
  )
}

/** Who saved a note or diagnosis last. Not everybody's login has a name. */
export function SavedBy({ row }: { row: Row }) {
  const { t } = useText()
  return row.saved?.by ? <p className="hint">{t('medicines.by', { name: `\u2068${row.saved.by}\u2069` })}</p> : null
}

/** One note or diagnosis. */
export function TextRow({ draft, row }: { draft: Draft; row: Row }) {
  const { t } = useText()
  const id = useId()
  const box = useRef<HTMLTextAreaElement & HTMLInputElement>(null)
  const isNew = row.added && draft.stateOf(row) === 'empty'
  useEffect(() => { if (isNew) box.current?.focus() }, [])
  const message = useMessage(draft, row)
  const typing = {
    id,
    ref: box,
    dir: 'auto',
    value: row.typed.text,
    onChange: (e: { target: { value: string } }) => draft.type(row, { text: e.target.value }),
    onBlur: () => void draft.save(row),
    'aria-invalid': message?.kind === 'mistake' || undefined,
    'aria-describedby': message ? `${id}-message` : undefined,
  }
  return (
    <div className="field">
      <div className="visit-line"><label htmlFor={id}>{t(`visits.${row.kind}`)}</label><RowState draft={draft} row={row} name={t(`visits.${row.kind}`)} /></div>
      {row.kind === 'note'
        ? <textarea rows={5} maxLength={100_000} {...typing} />
        : <input maxLength={500} autoComplete="off" {...typing} onKeyDown={(e) => { if (e.key === 'Enter') void draft.save(row) }} />}
      <SavedBy row={row} />
      {message && <Message id={`${id}-message`} draft={draft} row={row} name={t(`visits.${row.kind}`)} message={message} focus={() => box.current?.focus()} />}
    </div>
  )
}

/** Whether the focus leaves the row, and not only one of its fields. */
const leaving = (e: FocusEvent) => !e.currentTarget.contains(e.relatedTarget)

function RowState({ draft, row, name }: { draft: Draft; row: Row; name: string }) {
  const { t } = useText()
  const state = draft.stateOf(row)
  const kind = state === 'saved' ? 'ok' : state === 'unsaved' ? (row.left ? 'bad' : 'warn') : 'plain'
  return <span role="status">{state !== 'empty' && <><span className="hidden">{name}: </span><Status kind={kind}>{t(`visits.${state}`)}</Status></>}</span>
}

type Shown = { kind: 'theirs' | 'withdrawn' | 'mistake' | 'unusual' | 'failed'; text: string }

function useMessage(draft: Draft, row: Row): Shown | undefined {
  const { t, has } = useText()
  const amountOf = useAmount(draft.setup)
  // Inside a sentence, invisible marks do what <bdi> does elsewhere.
  const amount = (of: Measured) => {
    const { value, unit } = amountOf(of)
    return `\u2066${value}\u2069 \u2068${unit}\u2069`
  }
  const { theirs } = row
  if (theirs) return { kind: 'theirs', text: t('visits.theirs', { saved: theirs.vital ? amount(theirs) : `\u2068${theirs.text}\u2069` }) }
  if (row.withdrawn) return { kind: 'withdrawn', text: t('visits.withdrawn') }
  if (!row.left || draft.stateOf(row) !== 'unsaved') return
  if (row.error !== undefined) {
    const code = row.error instanceof Problem ? row.error.code : 'internal'
    if (code === 'invalid') return (row.error as Problem).fields.some((f) => f.name === 'step') ? { kind: 'failed', text: t('visits.stepWaits') } : { kind: 'mistake', text: t('visits.refused') }
    return { kind: 'failed', text: t(has(`problem.${code}`) ? `problem.${code}` : 'problem.internal') }
  }
  const content = contentOf(row, draft.setup)
  if ('mistake' in content) return { kind: 'mistake', text: t(content.mistake) }
  if (content.unusual) return { kind: 'unusual', text: t('visits.unusual', { value: amount(content.part) }) }
}

function Message({ id, draft, row, name, message, focus }: { id: string; draft: Draft; row: Row; name: string; message: Shown; focus: () => void }) {
  const { t } = useText()
  const act = (f: (row: Row) => void) => () => { focus(); f(row) }
  return (
    <div className="visit-line">
      <p id={id} role="alert" className={message.kind === 'unusual' ? undefined : 'mistake'}><span className="hidden">{name}: </span>{message.text}</p>
      <div className="actions">
        {message.kind === 'unusual' && <Button kind="other" onClick={act((r) => draft.confirm(r))}>{t('visits.confirm')}</Button>}
        {message.kind === 'failed' && <Button kind="other" onClick={act((r) => draft.save(r))}>{t('tryAgain')}</Button>}
        {message.kind === 'mistake' && row.saved && <Button kind="other" onClick={act((r) => draft.discard(r))}>{t('visits.putBack')}</Button>}
        {message.kind === 'withdrawn' && (
          <>
            <Button kind="other" onClick={() => { focusTitle(); draft.discard(row) }}>{t('visits.discard')}</Button>
            <Button kind="other" onClick={act((r) => draft.saveAsNew(r))}>{t('visits.saveAsNew')}</Button>
          </>
        )}
        {message.kind === 'theirs' && (
          <>
            <Button kind="other" onClick={act((r) => { draft.keepTheirs(r); if (r.saved?.shown) focusTitle() })}>{t('visits.useTheirs')}</Button>
            {/* A value that we can't express can't be corrected here, only recorded again. */}
            {!row.theirs?.shown && <Button kind="other" onClick={act((r) => draft.keepMine(r))}>{t('visits.useMine')}</Button>}
          </>
        )}
      </div>
    </div>
  )
}
