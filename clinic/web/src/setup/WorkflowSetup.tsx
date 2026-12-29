import { Button, Field, Panel, useText } from '@openfmr/kit'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { roles, type Role } from '../roles'
import { focusTitle } from '../visits/rows'
import { partNames, type Names, type PartName, type Step, type VisitType, type Workflow } from '../visits/setup'
import { useNames } from '../visits/steps'
import './workflowText'

const newId = () => crypto.randomUUID().slice(0, 8)
const without = (names?: Names) => {
  const kept = Object.entries(names ?? {}).filter(([, name]) => name)
  return kept.length ? { names: Object.fromEntries(kept) } : {}
}

/** Says only what differs from nothing, like the server. A step can only wait for one that is shown before it. */
function settle(steps: Step[]): Step[] {
  return steps.map(({ id, names, parts, role, hidden, required, after }, i) => {
    const first = after?.filter((a) => steps.slice(0, i).some((s) => s.id === a && !s.hidden)) ?? []
    return {
      id, ...without(names), parts: partNames.filter((p) => parts.includes(p)), ...(role && { role }),
      ...(hidden ? { hidden } : { ...(required && { required }), ...(first.length && { after: first }) }),
    }
  })
}

/** Kinds of visit and their steps, next to what will come of them. */
export default function WorkflowEditor({ setup, onChange }: { setup: Workflow; onChange: (setup: Workflow) => void }) {
  const { t } = useText()
  const { list, stepName } = useNames()
  const [openType, setOpenType] = useState('')
  const [openStep, setOpenStep] = useState('')
  const { types } = setup
  const type = types.find((v) => v.id === openType) ?? types.find((v) => !v.hidden) ?? types[0]!
  const { steps } = type
  const step = steps.find((s) => s.id === openStep)

  const typeName = (v: VisitType) => stepName({ names: v.names, name: v.names ? undefined : t(v.id === 'visit' ? 'visits.one' : 'setup.newType'), parts: [] })
  const nameOf = (s: Step) => (s.names || s.parts.length ? stepName(s) : t('setup.newStep'))
  const setTypes = (next: VisitType[]) => onChange({ types: next.map(({ id, names, hidden, steps }) => ({ id, ...without(names), ...(hidden && { hidden }), steps: settle(steps) })) })
  const setType = (id: string, change: Partial<VisitType>) => setTypes(types.map((v) => (v.id === id ? { ...v, ...change } : v)))
  const setSteps = (next: Step[]) => setType(type.id, { steps: next })
  const setStep = (id: string, change: Partial<Step>) => setSteps(steps.map((s) => (s.id === id ? { ...s, ...change } : s)))
  const take = (id: string, part: PartName, on: boolean) =>
    setSteps(steps.map((s) => ({ ...s, parts: s.id === id && on ? [...s.parts, part] : s.parts.filter((p) => p !== part) })))
  const show = (names: string[]) => names.map((name) => `\u2068${name}\u2069`)

  const shownTypes = types.filter((v) => !v.hidden)
  const empty = types.flatMap((v) => v.steps.filter((s) => !s.parts.length).map((s) => (types.length > 1 ? `${typeName(v)}: ${nameOf(s)}` : nameOf(s))))
  const wrong = [
    ...(empty.length ? [t('setup.wrong.parts', { names: list(show(empty)) })] : []),
    ...(shownTypes.length > 1 && shownTypes.some((v) => !v.names) ? [t('setup.wrong.names')] : []),
  ]
  const visible = steps.filter((s) => !s.hidden)

  function addType() {
    const id = newId()
    setTypes([...types, { id, steps: [{ id: 'all', parts: [...partNames] }] }])
    setOpenType(id)
    setOpenStep('')
  }
  function addStep() {
    const id = newId()
    // What no step has yet, so that a new one is of use at once.
    const free = partNames.find((p) => !steps.some((s) => s.parts.includes(p)))
    setSteps([...steps, { id, parts: free ? [free] : [] }])
    setOpenStep(id)
  }

  return (
    <>
      <div role="status" className={wrong.length ? undefined : 'hidden'}>{wrong.length > 0 && <div className="notice"><div>{wrong.map((w) => <p key={w}>{w}</p>)}</div></div>}</div>
      <Panel title={t('setup.types')} actions={<Button kind="other" disabled={types.length >= 20} onClick={addType}>{t('setup.addType')}</Button>}>
        <p className="hint">{t('setup.typesHint')}</p>
        <Lines heading={t('visits.type')} lines={types} nameOf={typeName} open={type.id} needed={shownTypes.length === 1 ? shownTypes[0]!.id : ''}
          onOpen={(id) => { setOpenType(id); setOpenStep('') }} onChange={setTypes} />
        <NameFields key={type.id} names={type.names} label={(language) => t('setup.typeName', { language })} onChange={(names) => setType(type.id, { names })} />
        {types.length > 1 && <div className="actions"><Remove field={typeName(type)} disabled={shownTypes.length === 1 && !type.hidden} onClick={() => setTypes(types.filter((v) => v !== type))} /></div>}
      </Panel>
      <Panel title={t('setup.stepsOf', { type: typeName(type) })} actions={<Button kind="other" disabled={steps.length >= 20} onClick={addStep}>{t('setup.addStep')}</Button>}>
        <p className="hint">{t('setup.requiredHint')}</p>
        <Lines heading={t('setup.step')} lines={steps} nameOf={nameOf} open={step?.id ?? ''} needed={visible.length === 1 ? visible[0]!.id : ''}
          onOpen={setOpenStep} onChange={setSteps}
          required={(s) => <input type="checkbox" aria-label={t('setup.requireField', { field: nameOf(s) })} checked={!!s.required} disabled={s.hidden} onChange={(e) => setStep(s.id, { required: e.target.checked })} />} />
      </Panel>
      {step && (
        <Panel title={nameOf(step)} actions={<Remove field={nameOf(step)} disabled={visible.length === 1 && !step.hidden} onClick={() => setSteps(steps.filter((s) => s !== step))} />}>
          <NameFields key={step.id} names={step.names} focus hint={t('setup.nameHint')} label={(language) => t('setup.nameIn', { language })} onChange={(names) => setStep(step.id, { names })} />
          <Several label={t('setup.parts')} hint={t('setup.partsHint')} options={partNames.map((p) => ({ value: p, label: t(`visits.${p}`) }))} chosen={step.parts} onChange={(p, on) => take(step.id, p, on)} />
          <div className="field">
            <label htmlFor="step-role">{t('setup.role')}</label>
            <p className="hint" id="step-role-hint">{t('setup.roleHint')}</p>
            <select id="step-role" aria-describedby="step-role-hint" value={step.role ?? ''} onChange={(e) => setStep(step.id, { role: (e.target.value || undefined) as Role | undefined })}>
              <option value="">{t('setup.anyone')}</option>
              {roles.map((r) => <option key={r} value={r}>{t(`role.${r}`)}</option>)}
            </select>
          </div>
          {!step.hidden && steps.indexOf(step) > steps.findIndex((s) => !s.hidden) && (
            <Several label={t('setup.after')} options={steps.slice(0, steps.indexOf(step)).filter((s) => !s.hidden).map((s) => ({ value: s.id, label: nameOf(s) }))} chosen={step.after ?? []}
              onChange={(id, on) => setStep(step.id, { after: steps.map((s) => s.id).filter((s) => (s === id ? on : step.after?.includes(s))) })} />
          )}
        </Panel>
      )}
      <Panel title={t('setup.howItGoes')}>
        <table className="table visit-steps">
          <thead><tr><th scope="col">{t('setup.step')}</th><th scope="col">{t('setup.parts')}</th><th scope="col">{t('setup.role')}</th></tr></thead>
          <tbody>
            {visible.map((s, i) => (
              <tr key={s.id}>
                <th scope="row">{i + 1}. <bdi>{nameOf(s)}</bdi></th>
                <td>
                  <p>{list(s.parts.map((p) => t(`visits.${p}`)))}</p>
                  {s.after && <p>{t('setup.goes.after', { names: list(show(steps.filter((o) => s.after!.includes(o.id)).map(nameOf))) })}</p>}
                  {s.required ? <p>{t('setup.goes.required')}</p> : !visible.some((o) => o.after?.includes(s.id)) && <p>{t('setup.goes.free')}</p>}
                </td>
                <td>{s.role ? t(`role.${s.role}`) : t('setup.anyone')}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Panel>
    </>
  )
}

/** A list to show, order and open. `needed` is the last one that is shown, which must stay. */
function Lines<L extends { id: string; hidden?: boolean }>({ heading, lines, nameOf, open, needed, required, onOpen, onChange }: {
  heading: string; lines: L[]; nameOf: (line: L) => string; open: string; needed: string; required?: (line: L) => ReactNode; onOpen: (id: string) => void; onChange: (lines: L[]) => void
}) {
  const { t } = useText()
  const [moved, setMoved] = useState('')
  const table = useRef<HTMLTableElement>(null)
  // The focus stays with what was moved. At an end only the other button still works.
  const focusNext = useRef('')
  useEffect(() => {
    if (focusNext.current) table.current?.querySelector<HTMLElement>(`[data-move="${focusNext.current}"]`)?.focus()
    focusNext.current = ''
  }, [lines])
  function move(from: number, to: number) {
    const next = [...lines]
    next.splice(to, 0, ...next.splice(from, 1))
    const way = to === 0 ? 'down' : to === lines.length - 1 ? 'up' : to < from ? 'up' : 'down'
    focusNext.current = `${lines[from]!.id}-${way}`
    setMoved(t('setup.moved', { field: nameOf(lines[from]!), place: to + 1 }))
    onChange(next)
  }
  return (
    <>
      <table className="table visit-steps" ref={table}>
        <thead><tr><th scope="col">{heading}</th><th scope="col">{t('setup.shown')}</th>{required && <th scope="col">{t('setup.required')}</th>}<th scope="col">{t('setup.order')}</th></tr></thead>
        <tbody>
          {lines.map((line, i) => {
            const field = nameOf(line)
            return (
              <tr key={line.id}>
                <th scope="row"><bdi>{field}</bdi></th>
                <td><input type="checkbox" aria-label={t('setup.showField', { field })} checked={!line.hidden} disabled={line.id === needed} onChange={(e) => onChange(lines.map((l) => (l === line ? { ...l, hidden: !e.target.checked } : l)))} /></td>
                {required && <td>{required(line)}</td>}
                <td>
                  <div className="actions">
                    <Button kind="other" data-move={`${line.id}-up`} disabled={i === 0} aria-label={t('setup.upField', { field })} onClick={() => move(i, i - 1)}>{t('setup.up')}</Button>
                    <Button kind="other" data-move={`${line.id}-down`} disabled={i === lines.length - 1} aria-label={t('setup.downField', { field })} onClick={() => move(i, i + 1)}>{t('setup.down')}</Button>
                    <Button kind="other" data-move={`${line.id}-open`} aria-pressed={line.id === open} aria-label={t('setup.changeOne', { field })} onClick={() => onOpen(line.id)}>{t('setup.change')}</Button>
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

function Remove({ field, disabled, onClick }: { field: string; disabled: boolean; onClick: () => void }) {
  const { t } = useText()
  return <Button kind="other" disabled={disabled} aria-label={t('setup.removeOne', { field })} onClick={() => { focusTitle(); onClick() }}>{t('setup.remove')}</Button>
}

/** What the clinic calls it, in every language of the app. */
function NameFields({ names = {}, label, hint, focus, onChange }: { names?: Names; label: (language: string) => string; hint?: string; focus?: boolean; onChange: (names: Names) => void }) {
  const { languages } = useText()
  return (
    <div className="form">
      {languages.map((l, i) => (
        <Field key={l.code} label={label(l.name)} hint={hint} lang={l.code} maxLength={100} autoComplete="off" autoFocus={focus && i === 0} value={names[l.code] ?? ''} onChange={(e) => onChange({ ...names, [l.code]: e.target.value })} />
      ))}
    </div>
  )
}

function Several<V extends string>({ label, hint, options, chosen, onChange }: { label: string; hint?: string; options: { value: V; label: string }[]; chosen: string[]; onChange: (value: V, on: boolean) => void }) {
  return (
    <fieldset className="field choice">
      <legend>{label}</legend>
      {hint && <p className="hint">{hint}</p>}
      <div className="options">
        {options.map((o) => <label key={o.value}><input type="checkbox" checked={chosen.includes(o.value)} onChange={(e) => onChange(o.value, e.target.checked)} />{o.label}</label>)}
      </div>
    </fieldset>
  )
}
