import { Button, Field, Panel, useText } from '@openfmr/kit'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { roles, type Role } from '../roles'
import { focusTitle } from '../visits/rows'
import { partNames, wordsIn, type Names, type PartName, type Step, type VisitType, type Workflow } from '../visits/setup'
import { useNames } from '../visits/steps'
import { sameSetup } from './setups'
import './workflowText'

const newId = () => crypto.randomUUID().slice(0, 8)
const without = (names?: Names) => {
  const kept = Object.entries(names ?? {}).filter(([, name]) => name)
  return kept.length ? { names: Object.fromEntries(kept) } : {}
}

/** Says only what differs from nothing, like the server. A step can only wait for one that is shown before it. */
function settle(steps: Step[]): Step[] {
  return steps.map(({ id, names, parts, role, hidden, required, after }, i) => {
    const first = steps.slice(0, i).filter((s) => !s.hidden && after?.includes(s.id)).map((s) => s.id)
    return {
      id, ...without(names), parts: partNames.filter((p) => parts.includes(p)), ...(role && { role }),
      ...(hidden ? { hidden } : { ...(required && { required }), ...(first.length && { after: first }) }),
    }
  })
}

/** Kinds of visit and their steps, next to what will come of them. */
export default function WorkflowEditor({ setup, onChange }: { setup: Workflow; onChange: (setup: Workflow) => void }) {
  const { t, language, languages } = useText()
  const { list, stepName } = useNames()
  const [openType, setOpenType] = useState('')
  const [openStep, setOpenStep] = useState('')
  // A hidden step requires nothing, and one that moved up waits for nobody. What was chosen for it
  // stays here, so that showing it or moving it back brings that back.
  const [chosen, setChosen] = useState({ wished: setup, settled: setup })
  const wished = sameSetup(chosen.settled, setup) ? chosen.wished : setup
  const { types } = setup
  const type = types.find((v) => v.id === openType) ?? types.find((v) => !v.hidden) ?? types[0]!
  const { steps } = type
  const step = steps.find((s) => s.id === openStep)

  const typeName = (v: VisitType) => wordsIn(v.names, language) ?? t(v.id === 'visit' ? 'visits.one' : 'setup.newType')
  const setTypes = (change: (types: VisitType[]) => VisitType[]) => {
    const next = { types: change(wished.types) }
    const settled = { types: next.types.map(({ id, names, hidden, steps }) => ({ id, ...without(names), ...(hidden && { hidden }), steps: settle(steps) })) }
    setChosen({ wished: next, settled })
    onChange(settled)
  }
  const setSteps = (change: (steps: Step[]) => Step[]) => setTypes((all) => all.map((v) => (v.id === type.id ? { ...v, steps: change(v.steps) } : v)))
  const setStep = (id: string, change: (step: Step) => Partial<Step>) => setSteps((all) => all.map((s) => (s.id === id ? { ...s, ...change(s) } : s)))
  const show = (names: string[]) => names.map((name) => `\u2068${name}\u2069`)

  const shownTypes = types.filter((v) => !v.hidden)
  // Like the server: two steps that look alike in some language would leave open whose note it is.
  const alike = shownTypes.filter((v) => languages.some(({ code }) => {
    const names = v.steps.filter((s) => !s.hidden).map((s) => wordsIn(s.names, code)?.trim().toLowerCase() ?? s.parts.join(' '))
    return new Set(names).size < names.length
  }))
  const wrong = [
    ...(alike.length ? [t('setup.wrong.stepNames', { types: list(show(alike.map(typeName))) })] : []),
    ...(shownTypes.length > 1 && shownTypes.some((v) => !v.names) ? [t('setup.wrong.names')] : []),
  ]
  const visible = steps.filter((s) => !s.hidden)
  const partName = (p: PartName) => t(`visits.${p}`)
  const never = partNames.filter((p) => !visible.some((s) => s.parts.includes(p)))
  const measuring = steps.find((s) => s.parts.includes('vitals'))

  function addType() {
    const id = newId()
    setTypes((all) => [...all, { id, steps: [{ id: 'all', parts: [...partNames] }] }])
    setOpenType(id)
    setOpenStep('')
  }
  function addStep() {
    const id = newId()
    // What no step has yet, or else notes, of which every step can have its own.
    setSteps((all) => [...all, { id, names: { [language]: t('setup.newStep') }, parts: [partNames.find((p) => !all.some((s) => s.parts.includes(p))) ?? 'notes'] }])
    setOpenStep(id)
  }

  return (
    <>
      <div role="status" className={wrong.length ? undefined : 'hidden'}>{wrong.length > 0 && <div className="notice"><div>{wrong.map((w) => <p key={w}>{w}</p>)}</div></div>}</div>
      <Panel title={t('setup.types')} actions={<Button kind="other" disabled={types.length >= 20} onClick={addType}>{t('setup.addType')}</Button>}>
        <p className="hint">{t('setup.typesHint')}</p>
        <Lines heading={t('visits.type')} lines={types} nameOf={typeName} open={type.id} needed={shownTypes.length === 1 ? shownTypes[0]!.id : ''}
          onOpen={(id) => { setOpenType(id); setOpenStep('') }} onChange={setTypes} />
        <NameFields key={type.id} names={type.names} label={(language) => t('setup.typeName', { language })} onChange={(names) => setTypes((all) => all.map((v) => (v.id === type.id ? { ...v, names } : v)))} />
        {types.length > 1 && <div className="actions"><Remove field={typeName(type)} disabled={shownTypes.length === 1 && !type.hidden} onClick={() => setTypes((all) => all.filter((v) => v.id !== type.id))} /></div>}
      </Panel>
      <Panel title={t('setup.stepsOf', { type: typeName(type) })} actions={<Button kind="other" disabled={steps.length >= 20} aria-describedby="steps-hint" onClick={addStep}>{t('setup.addStep')}</Button>}>
        <p className="hint" id="steps-hint">{t('setup.requiredHint')}{steps.length >= 20 && ` ${t('setup.noStep')}`}</p>
        <Lines heading={t('setup.step')} lines={steps} nameOf={stepName} open={step?.id ?? ''} needed={visible.length === 1 ? visible[0]!.id : ''}
          onOpen={setOpenStep} onChange={setSteps}
          required={(s) => <input type="checkbox" aria-label={t('setup.requireField', { field: stepName(s) })} checked={!!s.required} disabled={s.hidden} onChange={(e) => setStep(s.id, () => ({ required: e.target.checked }))} />} />
      </Panel>
      {step && (
        <Panel title={stepName(step)} actions={<Remove field={stepName(step)} disabled={visible.length === 1 && !step.hidden} onClick={() => setSteps((all) => all.filter((s) => s.id !== step.id))} />}>
          <NameFields key={step.id} names={step.names} focus hint={t('setup.nameHint')} label={(language) => t('setup.nameIn', { language })} onChange={(names) => setStep(step.id, () => ({ names }))} />
          <div className="field options"><label><input type="checkbox" checked={!!step.required} disabled={step.hidden} onChange={(e) => setStep(step.id, () => ({ required: e.target.checked }))} />{t('setup.requiredHere')}</label></div>
          <Several label={t('setup.parts')} hint={[t('setup.partsHint'), ...(measuring && measuring !== step ? [t('setup.vitalsOnce', { step: show([stepName(measuring)]).join() })] : [])].join(' ')}
            // Without anything to record, a step could never be done, so the last one stays.
            options={partNames.map((p) => ({ value: p, label: partName(p), disabled: (step.parts.length === 1 && step.parts[0] === p) || (p === 'vitals' && !!measuring && measuring !== step) }))}
            chosen={step.parts} onChange={(p, on) => setStep(step.id, ({ parts }) => ({ parts: [...parts.filter((o) => o !== p), ...(on ? [p] : [])] }))} />
          <div className="field">
            <label htmlFor="step-role">{t('setup.role')}</label>
            <p className="hint" id="step-role-hint">{t('setup.roleHint')}</p>
            <select id="step-role" aria-describedby="step-role-hint" value={step.role ?? ''} onChange={(e) => setStep(step.id, () => ({ role: (e.target.value || undefined) as Role | undefined }))}>
              <option value="">{t('setup.anyone')}</option>
              {roles.map((r) => <option key={r} value={r}>{t(`role.${r}`)}</option>)}
            </select>
          </div>
          {!step.hidden && steps.indexOf(step) > steps.findIndex((s) => !s.hidden) && (
            <Several label={t('setup.after')} options={steps.slice(0, steps.indexOf(step)).filter((s) => !s.hidden).map((s) => ({ value: s.id, label: stepName(s) }))} chosen={step.after ?? []}
              onChange={(id, on) => setStep(step.id, ({ after = [] }) => ({ after: [...after.filter((a) => a !== id), ...(on ? [id] : [])] }))} />
          )}
        </Panel>
      )}
      <Panel title={t('setup.howItGoes')}>
        <table className="table visit-steps">
          <thead><tr><th scope="col">{t('setup.step')}</th><th scope="col">{t('setup.parts')}</th><th scope="col">{t('setup.role')}</th></tr></thead>
          <tbody>
            {visible.map((s, i) => (
              <tr key={s.id}>
                <th scope="row">{i + 1}. <bdi>{stepName(s)}</bdi></th>
                <td>
                  <p>{list(s.parts.map(partName))}</p>
                  {s.after && <p>{t('setup.goes.after', { names: list(show(steps.filter((o) => s.after!.includes(o.id)).map(stepName))) })}</p>}
                  {s.required ? <p>{t('setup.goes.required')}</p> : !visible.some((o) => o.after?.includes(s.id)) && <p>{t('setup.goes.free')}</p>}
                </td>
                <td>{s.role ? t(`role.${s.role}`) : t('setup.anyone')}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {never.length > 0 && <p>{t('setup.goes.never', { names: list(never.map(partName)) })}</p>}
      </Panel>
    </>
  )
}

/** A list to show, order and open. `needed` is the last one that is shown, which must stay. */
function Lines<L extends { id: string; hidden?: boolean }>({ heading, lines, nameOf, open, needed, required, onOpen, onChange }: {
  heading: string; lines: L[]; nameOf: (line: L) => string; open: string; needed: string; required?: (line: L) => ReactNode; onOpen: (id: string) => void; onChange: (change: (lines: L[]) => L[]) => void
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
    const way = to === 0 ? 'down' : to === lines.length - 1 ? 'up' : to < from ? 'up' : 'down'
    focusNext.current = `${lines[from]!.id}-${way}`
    setMoved(t('setup.moved', { field: nameOf(lines[from]!), place: to + 1 }))
    onChange((all) => {
      const next = [...all]
      next.splice(to, 0, ...next.splice(from, 1))
      return next
    })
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
                <td><input type="checkbox" aria-label={t('setup.showField', { field })} checked={!line.hidden} disabled={line.id === needed} onChange={(e) => onChange((all) => all.map((l) => (l.id === line.id ? { ...l, hidden: !e.target.checked } : l)))} /></td>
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
  const { t, language, languages } = useText()
  return (
    <div className="form">
      {languages.map((l) => (
        <Field key={l.code} label={label(l.name)} hint={hint} lang={l.code} maxLength={100} autoComplete="off" autoFocus={focus && l.code === language}
          // The name of a new step is there only until somebody types a better one.
          onFocus={(e) => { if (e.target.value === t('setup.newStep')) e.target.select() }} value={names[l.code] ?? ''} onChange={(e) => onChange({ ...names, [l.code]: e.target.value })} />
      ))}
    </div>
  )
}

function Several<V extends string>({ label, hint, options, chosen, onChange }: { label: string; hint?: string; options: { value: V; label: string; disabled?: boolean }[]; chosen: string[]; onChange: (value: V, on: boolean) => void }) {
  return (
    <fieldset className="field choice">
      <legend>{label}</legend>
      {hint && <p className="hint">{hint}</p>}
      <div className="options">
        {options.map((o) => <label key={o.value}><input type="checkbox" disabled={o.disabled} checked={chosen.includes(o.value)} onChange={(e) => onChange(o.value, e.target.checked)} />{o.label}</label>)}
      </div>
    </fieldset>
  )
}
