import { Button, Field, formatDateTime, Panel, ProblemNotice, Status, useText } from '@openfmr/kit'
import { Fragment, useState } from 'react'
import { Prescriptions } from '../medicines/Prescriptions'
import { kindOf, type Draft, type Row, type Skipped } from './draft'
import { Amount, focusTitle, SavedBy, TextRow, useVitalName, VitalRow } from './rows'
import { wordsIn, type Names, type PartName, type Step } from './setup'

/** Names of steps, in the language of whoever looks. */
export function useNames() {
  const { t, language } = useText()
  const list = (names: string[]) => new Intl.ListFormat(language, { type: 'conjunction' }).format([...new Set(names)])
  const stepName = (step: { names?: Names; parts: readonly PartName[] }) =>
    wordsIn(step.names, language) ?? list(step.parts.map((p) => t(`visits.${p}`)))
  return { list, stepName }
}

/** One step of the visit: who does it, whether it is done, and what is recorded in it. */
export function StepPanel({ draft, step, over }: { draft: Draft; step: Step; over: boolean }) {
  const { t, has } = useText()
  const { stepName, list } = useNames()
  const [error, setError] = useState<unknown>()
  const [busy, setBusy] = useState(false)
  const title = stepName(step)
  const skips = draft.skipsOf(step)
  const waits = over || step.parts.every(draft.mayNotSee) ? [] : draft.waitsFor(step)
  const rowsOf = (part: PartName) => draft.rowsOf(step, part).filter((r) => !over || r.saved)
  // What is recorded always shows, also in a part that is hidden or must wait.
  const parts = step.parts.filter((p) => rowsOf(p).length || (draft.mayNotSee(p) && !step.hidden) || !(step.hidden || waits.length || (p === 'vitals' && !draft.asksVitals)))
  if (!parts.length && !waits.length && !(skips.length && !step.hidden)) return null

  const alone = step.parts.length === 1
  const matters = draft.matters(step)
  const done = draft.isDone(step)
  const typed = draft.reasons.get(step.id)
  // If a colleague was faster, what is typed stays until the person drops it.
  const skipping = !over && typed !== undefined && (!done || !!typed.trim())
  const mayAdd = (part: PartName) => !over && !step.hidden && !waits.length && part !== 'vitals' && part !== 'prescriptions' && !draft.mayNotSee(part) && rowsOf(part).every((r) => draft.stateOf(r) !== 'empty')
  const add = (part: PartName) => mayAdd(part) && <Button kind="other" onClick={() => draft.add(step, part)}>{t(`visits.add.${kindOf[part]}`)}</Button>
  const skipButton = `skip-${step.id}`

  async function look() {
    setBusy(true)
    setError(undefined)
    try {
      await draft.load()
      if (!draft.waitsFor(step).length) focusTitle()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  const who = step.role && has(`role.${step.role}`) && t('visits.who', { role: t(`role.${step.role}`) })
  const state = skips.length ? <Status>{t('visits.skipped')}</Status>
    : done ? <Status kind="ok">{t('visits.done')}</Status>
    : over ? <Status kind="warn">{t('visits.notDone')}</Status>
    : waits.length ? <Status>{t('visits.waiting')}</Status>
    : <Status kind="warn">{t(step.required ? 'visits.needed' : 'visits.notDone')}</Status>
  const head = (who || matters || waits.length > 0 || skips.length > 0) && (
    <span className="visit-step">
      {who && <span className="hint">{who}</span>}
      <span role="status"><span className="hidden">{title}: </span>{(matters || waits.length > 0 || skips.length > 0) && state}</span>
    </span>
  )
  const maySkip = !over && !done && !skipping && matters
  return (
    <Panel title={title} actions={(head || maySkip || alone) && (
      <>
        {head}
        {maySkip && <Button id={skipButton} kind="other" aria-label={t('visits.skipOne', { step: title })} onClick={() => draft.setReason(step.id, '')}>{t('visits.skip')}</Button>}
        {alone && add(step.parts[0]!)}
      </>
    )}>
      {skips.map((s) => <Skip key={s.at} skip={s} />)}
      {skipping && (
        <SkipForm draft={draft} step={step} onClose={() => {
          setTimeout(() => (document.getElementById(skipButton) ?? document.querySelector('h1'))?.focus())
        }} />
      )}
      {error !== undefined && <ProblemNotice error={error} />}
      {waits.length > 0 && (
        <div className="visit-line">
          <p>{t('visits.waits', { names: list(waits.map(stepName)) })}</p>
          <Button kind="other" busy={busy} onClick={look}>{t('visits.lookAgain')}</Button>
        </div>
      )}
      {parts.map((part) => {
        const rows = rowsOf(part)
        const content = draft.mayNotSee(part) ? <p>{t('visits.notAllowed')}</p> : part === 'prescriptions' ? <Prescriptions draft={draft} step={step} may={!over && !step.hidden && !waits.length} /> : over ? <Recorded draft={draft} part={part} rows={rows} /> : <Editable draft={draft} part={part} rows={rows} />
        return alone ? <Fragment key={part}>{content}</Fragment> : (
          <div key={part} className="visit-part">
            <div className="visit-line"><h3>{t(`visits.${part}`)}</h3>{add(part)}</div>
            {content}
          </div>
        )
      })}
    </Panel>
  )
}

function Editable({ draft, part, rows }: { draft: Draft; part: PartName; rows: Row[] }) {
  const { t } = useText()
  if (part !== 'vitals') return rows.map((r) => <TextRow key={r.id} draft={draft} row={r} />)
  return (
    <table className="table visit-vitals" aria-label={t('visits.vitals')}>
      <thead><tr>{['visits.measured', 'visits.value', 'visits.savedHeading'].map((k) => <th key={k} scope="col">{t(k)}</th>)}</tr></thead>
      <tbody>{rows.map((r) => <VitalRow key={r.id} draft={draft} row={r} />)}</tbody>
    </table>
  )
}

function Recorded({ draft, part, rows }: { draft: Draft; part: PartName; rows: Row[] }) {
  const { t } = useText()
  const vitalName = useVitalName(draft)
  if (!rows.length) return <p>{t('visits.nothing')}</p>
  if (part !== 'vitals') return rows.map((r) => <div key={r.id}><p className="visit-text" dir="auto">{r.saved!.text}</p><SavedBy row={r} /></div>)
  return (
    <table className="table" aria-label={t('visits.vitals')}>
      <thead><tr>{['visits.measured', 'visits.value'].map((k) => <th key={k} scope="col">{t(k)}</th>)}</tr></thead>
      <tbody>
        {rows.map((r) => {
          const { name, time } = vitalName(r)
          return <tr key={r.id}><th scope="row">{name}{time && <> <span className="hint">{time}</span></>}</th><td><Amount setup={draft.setup} of={r.saved!} /></td></tr>
        })}
      </tbody>
    </table>
  )
}

/** Why a step was left out, by whom and when. */
function Skip({ skip }: { skip: Skipped }) {
  const { t, has, language } = useText()
  const role = has(`role.${skip.role}`) && t(`role.${skip.role}`)
  return (
    <div>
      <p>{t('visits.skippedWhy')} <bdi>{skip.reason}</bdi></p>
      <p className="hint">{[skip.by, role, formatDateTime(skip.at, language)].filter(Boolean).map((x, i) => <span key={i}>{i > 0 && ' · '}<bdi>{x}</bdi></span>)}</p>
    </div>
  )
}

/** Skipped steps that this visit's steps don't show, because its own can't be read. */
export function OtherSkips({ skips = [] }: { skips?: Skipped[] }) {
  const { t } = useText()
  const { stepName } = useNames()
  if (!skips.length) return null
  return (
    <Panel title={t('visits.skippedSteps')}>
      {skips.map((s) => <div key={s.step + s.at}><h3><bdi>{stepName(s)}</bdi></h3><Skip skip={s} /></div>)}
    </Panel>
  )
}

function SkipForm({ draft, step, onClose }: { draft: Draft; step: Step; onClose: () => void }) {
  const { t } = useText()
  const reason = draft.reasons.get(step.id) ?? ''
  const [asked, setAsked] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()

  async function skip() {
    setAsked(true)
    if (!reason.trim() || busy) return
    setBusy(true)
    setError(undefined)
    try {
      await draft.skip(step)
      onClose()
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }
  return (
    <div className="visit-part">
      {error !== undefined && <ProblemNotice error={error} />}
      <Field label={t('visits.skipReason')} hint={t('visits.skipHint')} error={asked && !reason.trim() ? t('visits.skipNeeded') : undefined} required autoFocus={!reason} maxLength={500} autoComplete="off"
        value={reason} onChange={(e) => draft.setReason(step.id, e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') void skip() }} />
      <div className="actions">
        <Button busy={busy} onClick={skip}>{t('visits.skipNow')}</Button>
        <Button kind="other" onClick={() => { draft.setReason(step.id); onClose() }}>{t('visits.finishNo')}</Button>
      </div>
    </div>
  )
}
