import { Button } from '@openfmr/kit'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useEditorText } from './editorText'

type Shown = { id: string; hidden?: boolean; required?: boolean }

/** Order, show and require the parts of a form. `more` are further columns. */
export function FieldTable<R extends Shown>({ rows, heading, label, nameOf, mayHide = () => true, more = [], onChange }: {
  rows: R[]
  heading: string
  /** For screen readers, where a page has several of these. */
  label: string
  nameOf: (row: R) => string
  mayHide?: (row: R) => boolean
  more?: { heading: string; /** It explains itself without the heading. */ named?: boolean; cell: (row: R) => ReactNode }[]
  onChange: (rows: R[]) => void
}) {
  const { t } = useEditorText()
  const { box, moved, setMoved, follow } = useMoves<HTMLTableElement>(rows)
  const set = (id: string, { hidden, required }: { hidden?: boolean; required?: boolean }) =>
    onChange(rows.map((r) => (r.id === id ? tidy({ ...r, hidden, required }) : r)))
  function move(from: number, to: number) {
    onChange(swapped(rows, from, to))
    setMoved(t('setup.moved', { field: nameOf(rows[from]!), place: to + 1 }))
    follow(rows[from]!.id, to, rows.length, to < from)
  }
  return (
    <>
      {/* The roles stay when a phone shows it in lines, which would take them away. */}
      <table role="table" className="table field-table" ref={box} aria-label={label}>
        <thead role="rowgroup"><tr role="row">{[heading, t('setup.shown'), t('setup.required'), ...more.map((m) => m.heading), t('setup.order')].map((h) => <th key={h} role="columnheader" scope="col">{h}</th>)}</tr></thead>
        <tbody role="rowgroup">
          {rows.map((r, i) => {
            const field = nameOf(r)
            return (
              <tr key={r.id} role="row">
                <th role="rowheader" scope="row"><bdi>{field}</bdi></th>
                <td role="cell" data-heading={t('setup.shown')}><input type="checkbox" aria-label={t('setup.showField', { field })} checked={!r.hidden} disabled={!r.hidden && !mayHide(r)} onChange={(e) => set(r.id, { hidden: !e.target.checked, required: e.target.checked && r.required })} /></td>
                <td role="cell" data-heading={t('setup.required')}><input type="checkbox" aria-label={t('setup.requireField', { field })} checked={!!r.required} disabled={r.hidden} onChange={(e) => set(r.id, { required: e.target.checked })} /></td>
                {more.map((m) => <td key={m.heading} role="cell" data-heading={m.named ? undefined : m.heading}>{m.cell(r)}</td>)}
                <td role="cell">
                  <div className="actions">
                    <Button kind="other" data-move={`${r.id}-up`} disabled={i === 0} aria-label={t('setup.upField', { field })} onClick={() => move(i, i - 1)}>{t('setup.up')}</Button>
                    <Button kind="other" data-move={`${r.id}-down`} disabled={i === rows.length - 1} aria-label={t('setup.downField', { field })} onClick={() => move(i, i + 1)}>{t('setup.down')}</Button>
                  </div>
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
      <p className="hidden" role="status">{moved}</p>
    </>
  )
}

/** Leaves out what is not switched on, like the server does. */
const tidy = <R extends Shown>({ hidden, required, ...rest }: R) => ({ ...rest, ...(hidden && { hidden }), ...(required && { required }) }) as R

export function swapped<T>(list: T[], from: number, to: number) {
  const next = [...list]
  next.splice(to, 0, ...next.splice(from, 1))
  return next
}

/** Keeps the focus on what was moved. At an end only the other button still works. */
export function useMoves<E extends HTMLElement>(list: unknown) {
  const box = useRef<E>(null)
  const next = useRef('')
  const [moved, setMoved] = useState('')
  useEffect(() => {
    if (next.current) box.current?.querySelector<HTMLElement>(`[data-move="${next.current}"]`)?.focus()
    next.current = ''
  }, [list])
  const follow = (id: string, to: number, count: number, up: boolean) => {
    next.current = `${id}-${to === 0 ? 'down' : to === count - 1 || up ? 'up' : 'down'}`
  }
  return { box, moved, setMoved, follow }
}
