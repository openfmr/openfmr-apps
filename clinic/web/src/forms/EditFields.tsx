import { Button, Field, Panel, Status } from '@openfmr/kit'
import { useEffect, useId, useRef, useState } from 'react'
import { useEditorText } from './editorText'
import type { Label, SetupField, Words } from './fields'
import { FieldTable, swapped, useMoves } from './FieldTable'
import { useWords } from './useWords'

// The server has the same limits.
const mostFields = 60
const mostOptions = 50
const longestWords = 200
const kinds = ['text', 'longText', 'number', 'date', 'choice', 'yesNo'] as const

/** The table of a form's fields, with the clinic's own ones, and the details of the one that is open. */
export function EditFields({ title, fields, usualName, mayHide, onChange }: {
  title: string
  fields: SetupField[]
  /** What the app itself calls one of its fields. */
  usualName?: (id: string) => Label
  mayHide?: (field: SetupField) => boolean
  onChange: (fields: SetupField[]) => void
}) {
  const { t } = useEditorText()
  const words = useWords()
  const id = useId()
  const [kind, setKind] = useState<(typeof kinds)[number]>('text')
  const [openId, setOpenId] = useState('')
  const [said, setSaid] = useState('')
  const box = useRef<HTMLDivElement>(null)
  const opened = fields.find((f) => f.id === openId)
  const nameOf = (f: SetupField) => words(f.label ?? usualName?.(f.id) ?? {}) || t('fields.new')

  function open(field: string) {
    setOpenId(field)
    setSaid('')
  }
  useEffect(() => {
    if (openId) document.getElementById(`${id}-details`)?.querySelector('input')?.focus()
  }, [openId])
  /** The details go away, so the focus goes back to the table. */
  function close(removed = false) {
    const to = removed ? `#${CSS.escape(`${id}-kind`)}` : `[data-change="${openId}"]`
    box.current?.querySelector<HTMLElement>(to)?.focus()
    setOpenId('')
  }
  function add() {
    const label = {}
    const field: SetupField = { id: crypto.randomUUID(), kind, label, ...(kind === 'choice' && { options: [newOption(), newOption()] }) }
    onChange([...fields, field])
    open(field.id)
  }
  const kindOf = (f: SetupField) => f.kind && t(`fields.kind.${f.kind}`)
  return (
    <div ref={box} className="parts">
      <Panel title={title}>
        {fields.length ? (
          <FieldTable
            rows={fields} heading={t('setup.field')} label={title} nameOf={nameOf} mayHide={mayHide} onChange={onChange}
            more={[{ heading: t('fields.details'), named: true, cell: (f) => (
              <div className="actions">
                <Button kind="other" data-change={f.id} aria-label={t('fields.changeField', { field: nameOf(f) })} aria-expanded={f.id === openId} onClick={() => open(f.id)}>{t('fields.change')}</Button>
                <span className="hint">{kindOf(f)} {lacks(f) && <Status kind="warn">{t('fields.unfinished')}</Status>}</span>
              </div>
            ) }]}
          />
        ) : <p>{t('fields.none')}</p>}
        <div className="row">
          <div className="field">
            <label htmlFor={`${id}-kind`}>{t('fields.kindOfNew')}</label>
            <select id={`${id}-kind`} value={kind} onChange={(e) => setKind(e.target.value as typeof kind)}>
              {kinds.map((k) => <option key={k} value={k}>{t(`fields.kind.${k}`)}</option>)}
            </select>
          </div>
          <Button kind="other" disabled={fields.length >= mostFields} onClick={add}>{t('fields.add')}</Button>
        </div>
        {fields.length >= mostFields && <p className="hint">{t('fields.full')}</p>}
        <p className="hidden" role="status">{said}</p>
      </Panel>
      {opened && (
        <div id={`${id}-details`}>
          <Details
            key={opened.id} field={opened} name={nameOf(opened)} usual={usualName && !opened.kind ? words(usualName(opened.id)) : undefined}
            onChange={(field) => onChange(fields.map((f) => (f.id === field.id ? field : f)))}
            onClose={() => close()}
            onRemove={() => {
              close(true)
              setSaid(t('fields.removed', { field: nameOf(opened) }))
              onChange(fields.filter((f) => f !== opened))
            }}
          />
        </div>
      )}
    </div>
  )
}

function Details({ field, name, usual, onChange, onClose, onRemove }: { field: SetupField; name: string; usual?: string; onChange: (field: SetupField) => void; onClose: () => void; onRemove: () => void }) {
  const { t } = useEditorText()
  const missing = lacks(field)
  const rename = (label: Words) => {
    const { label: _, ...rest } = field
    onChange(field.kind || Object.keys(label).length ? { ...rest, label } : rest)
  }
  return (
    <Panel title={t('fields.edit', { field: name })} actions={<Button kind="other" onClick={onClose}>{t('fields.done')}</Button>}>
      <div className="form">
        <InEveryLanguage words={field.label ?? {}} label={field.kind ? 'fields.question' : 'fields.name'} onChange={rename} />
      </div>
      <p className="hint">{field.kind ? t('fields.fallback') : t('fields.usualName', { name: usual ?? '' })}</p>
      {field.options && <Options options={field.options} onChange={(options) => onChange({ ...field, options })} />}
      {missing && <p role="status"><Status kind="warn">{t(missing)}</Status></p>}
      {field.kind && (
        <>
          <p className="hint">{t('fields.kindStays', { kind: t(`fields.kind.${field.kind}`) })}</p>
          <div className="row">
            <Button kind="other" onClick={onRemove}>{t('fields.remove')}</Button>
          </div>
          <p className="hint">{t('fields.removeHint')}</p>
        </>
      )}
    </Panel>
  )
}

function Options({ options, onChange }: { options: NonNullable<SetupField['options']>; onChange: (options: NonNullable<SetupField['options']>) => void }) {
  const { t } = useEditorText()
  const { box, moved, setMoved, follow } = useMoves<HTMLDivElement>(options)
  const [focus, setFocus] = useState('')
  useEffect(() => {
    if (focus) box.current?.querySelector<HTMLElement>(`[data-choice="${focus}"] input`)?.focus()
    setFocus('')
  }, [focus])
  function move(from: number, to: number) {
    onChange(swapped(options, from, to))
    setMoved(t('fields.choiceMoved', { number: to + 1 }))
    follow(options[from]!.id, to, options.length, to < from)
  }
  return (
    <div ref={box} className="parts">
      <h3>{t('fields.choices')}</h3>
      {options.map((o, i) => {
        const number = i + 1
        return (
          <div key={o.id} className="row" data-choice={o.id}>
            <InEveryLanguage words={o.label} label="fields.choice" number={number} onChange={(label) => onChange(options.map((other) => (other === o ? { ...o, label } : other)))} />
            <Button kind="other" data-move={`${o.id}-up`} disabled={i === 0} aria-label={t('fields.upChoice', { number })} onClick={() => move(i, i - 1)}>{t('setup.up')}</Button>
            <Button kind="other" data-move={`${o.id}-down`} disabled={i === options.length - 1} aria-label={t('fields.downChoice', { number })} onClick={() => move(i, i + 1)}>{t('setup.down')}</Button>
            <Button kind="other" disabled={options.length <= 2} aria-label={t('fields.removeChoice', { number })} onClick={() => { onChange(options.filter((other) => other !== o)); setFocus(options[i === 0 ? 1 : i - 1]!.id) }}>{t('fields.removeShort')}</Button>
          </div>
        )
      })}
      <div className="actions">
        <Button kind="other" disabled={options.length >= mostOptions} onClick={() => { const added = newOption(); onChange([...options, added]); setFocus(added.id) }}>{t('fields.addChoice')}</Button>
      </div>
      <p className="hidden" role="status">{moved}</p>
    </div>
  )
}

/** One box for each language of the app. */
function InEveryLanguage({ words, label, number, onChange }: { words: Words; label: string; number?: number; onChange: (words: Words) => void }) {
  const { t, languages } = useEditorText()
  return languages.map(({ code, name }) => (
    <Field key={code} lang={code} label={t(label, { language: name, number: number ?? '' })} maxLength={longestWords} autoComplete="off" value={words[code] ?? ''} onChange={(e) => {
      const { [code]: _, ...rest } = words
      onChange(e.target.value ? { ...rest, [code]: e.target.value } : rest)
    }} />
  ))
}

const newOption = () => ({ id: crypto.randomUUID(), label: {} })

/** The key of what an own field still needs. The server refuses it until then. */
function lacks({ kind, label = {}, options }: SetupField) {
  const said = (words: Words) => Object.values(words).some((w) => w.trim())
  if (!kind) return
  if (!said(label)) return 'fields.needsQuestion'
  if (!options) return
  const all = options.flatMap((o) => Object.entries(o.label).filter(([, w]) => w.trim()).map(([code, w]) => `${code} ${w.trim().replace(/\s+/g, ' ')}`))
  if (options.length < 2 || !options.every((o) => said(o.label)) || new Set(all).size < all.length) return 'fields.needsChoices'
}
