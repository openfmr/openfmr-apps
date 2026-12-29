import { Button, Problem, Status, useText } from '@openfmr/kit'
import { useEffect, useId, useRef, type FocusEvent, type KeyboardEvent } from 'react'
import { contentOf, type Draft, type Row } from './draft'
import { unitsOf, vitalIn } from './setup'
import { hasLower } from './values'

/** One vital sign: its name, value, unit and whether it is saved. */
export function VitalRow({ draft, row }: { draft: Draft; row: Row }) {
  const { t, has } = useText()
  const id = useId()
  const vital = vitalIn(draft.setup, row.vital!)
  const name = t(vital.label)
  const units = unitsOf(vital, row.typed.unit)
  const unitName = (code: string, label: string) => (has(`visits.unit.${code}`) ? t(`visits.unit.${code}`) : label)
  const message = useMessage(draft, row)
  const typing = {
    inputMode: 'decimal' as const,
    autoComplete: 'off',
    maxLength: 20,
    onKeyDown: (e: KeyboardEvent) => { if (e.key === 'Enter') void draft.save(row) },
    'aria-invalid': message?.kind === 'mistake' || undefined,
    'aria-describedby': message ? `${id}-message` : undefined,
  }
  return (
    <>
      <tr onBlur={(e) => leaving(e) && void draft.save(row)}>
        <th scope="row">
          {hasLower(vital) ? <>{name} <span className="hint">{t('visits.upperLower')}</span></> : <label htmlFor={id}>{name}</label>}
        </th>
        <td>
          <div className="field visit-pair">
            <input id={id} size={6} value={row.typed.value} onChange={(e) => draft.type(row, { value: e.target.value })} aria-label={hasLower(vital) ? t('visits.upper', { name }) : undefined} {...typing} />
            {hasLower(vital) && <><span aria-hidden="true">/</span><input size={6} value={row.typed.lowerValue} onChange={(e) => draft.type(row, { lowerValue: e.target.value })} aria-label={t('visits.lower', { name })} {...typing} /></>}
          </div>
        </td>
        <td>
          {units.length > 1 ? (
            <div className="field">
              <select value={row.typed.unit} onChange={(e) => draft.type(row, { unit: e.target.value })} aria-label={t('visits.unitOf', { name })}>
                {units.map((u) => <option key={u.code} value={u.code}>{unitName(u.code, u.label)}</option>)}
              </select>
            </div>
          ) : units.map((u) => <bdi key={u.code}>{unitName(u.code, u.label)}</bdi>)}
        </td>
        <td><RowState draft={draft} row={row} /></td>
      </tr>
      {message && <tr><td colSpan={4}><Message id={`${id}-message`} draft={draft} row={row} message={message} /></td></tr>}
    </>
  )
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
      <div className="visit-line"><label htmlFor={id}>{t(`visits.${row.kind}`)}</label><RowState draft={draft} row={row} /></div>
      {row.kind === 'note'
        ? <textarea rows={5} maxLength={100_000} {...typing} />
        : <input maxLength={500} autoComplete="off" {...typing} onKeyDown={(e) => { if (e.key === 'Enter') void draft.save(row) }} />}
      {message && <Message id={`${id}-message`} draft={draft} row={row} message={message} />}
    </div>
  )
}

/** Whether the focus leaves the row, and not only one of its fields. */
const leaving = (e: FocusEvent) => !e.currentTarget.contains(e.relatedTarget)

function RowState({ draft, row }: { draft: Draft; row: Row }) {
  const { t } = useText()
  const state = draft.stateOf(row)
  const kind = state === 'saved' ? 'ok' : state === 'unsaved' ? (row.left ? 'bad' : 'warn') : 'plain'
  return <span role="status">{state !== 'empty' && <Status kind={kind}>{t(`visits.${state}`)}</Status>}</span>
}

type Shown = { kind: 'theirs' | 'mistake' | 'unusual' | 'failed'; text: string }

function useMessage(draft: Draft, row: Row): Shown | undefined {
  const { t, has } = useText()
  const { theirs } = row
  if (theirs) {
    const saved = theirs.text ?? [theirs.value, theirs.lowerValue].filter(Boolean).join(' / ')
    return { kind: 'theirs', text: t('visits.theirs', { saved: `\u2068${saved}\u2069` }) }
  }
  if (!row.left || draft.stateOf(row) !== 'unsaved') return
  if (row.error !== undefined) {
    const code = row.error instanceof Problem ? row.error.code : 'internal'
    if (code === 'invalid') return { kind: 'mistake', text: t('visits.refused') }
    return { kind: 'failed', text: t(has(`problem.${code}`) ? `problem.${code}` : 'problem.internal') }
  }
  const content = contentOf(row, draft.setup)
  if ('mistake' in content) return { kind: 'mistake', text: t(content.mistake) }
  if (content.unusual) return { kind: 'unusual', text: t('visits.unusual', { value: `\u2066${content.unusual}\u2069` }) }
}

function Message({ id, draft, row, message }: { id: string; draft: Draft; row: Row; message: Shown }) {
  const { t } = useText()
  return (
    <div className="visit-line">
      <p id={id} role="alert" className={message.kind === 'unusual' ? undefined : 'mistake'}>{message.text}</p>
      <div className="actions">
        {message.kind === 'unusual' && <Button kind="other" onClick={() => draft.confirm(row)}>{t('visits.confirm')}</Button>}
        {message.kind === 'failed' && <Button kind="other" onClick={() => draft.save(row)}>{t('tryAgain')}</Button>}
        {message.kind === 'mistake' && row.saved && <Button kind="other" onClick={() => draft.discard(row)}>{t('visits.putBack')}</Button>}
        {message.kind === 'theirs' && (
          <>
            <Button kind="other" onClick={() => draft.keepTheirs(row)}>{t('visits.useTheirs')}</Button>
            <Button kind="other" onClick={() => draft.keepMine(row)}>{t('visits.useMine')}</Button>
          </>
        )}
      </div>
    </div>
  )
}
