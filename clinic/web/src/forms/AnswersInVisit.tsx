import { Button, Panel, Problem, ProblemNotice, Status, useText } from '@openfmr/kit'
import { useEffect, useState, useSyncExternalStore, type FocusEvent } from 'react'
import type { FieldSetup } from './fields'
import { OneField } from './OneField'
import { useWords } from './useWords'
import { Value } from './Value'
import { answersOf, keepAnswers } from './visitAnswers'

/** The clinic's own questions in a visit. Each answer is saved when the person leaves its field. */
export function AnswersInVisit({ visitId, closed, onChanged }: { visitId: string; closed: boolean; /** Somebody changed the visit itself. */ onChanged: () => unknown }) {
  const { t } = useText()
  const words = useWords()
  const [answers] = useState(() => answersOf(visitId))
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  useSyncExternalStore(answers.subscribe, answers.snapshot)
  useEffect(() => keepAnswers(answers), [answers])
  useEffect(() => {
    const stop = new AbortController()
    setError(undefined)
    answers.load(stop.signal).catch((e) => stop.signal.aborted || setError(e))
    return () => stop.abort()
  }, [answers, again])
  const changed = !closed && answers.error instanceof Problem && answers.error.code === 'changed_by_someone_else'
  useEffect(() => {
    if (changed) onChanged()
  }, [changed])

  const { fields, unsaved } = answers
  const shown = closed ? [] : fields.filter((f) => !f.hidden || unsaved.includes(f))
  const recorded = fields.filter((f) => !shown.includes(f) && answers.saved(f.id))
  if (!shown.length && !recorded.length && !unsaved.length) return error === undefined ? null : <ProblemNotice error={error} retry={() => setAgain(again + 1)} />
  return (
    <Panel title={t('forms.title')}>
      {error !== undefined ? <ProblemNotice error={error} retry={() => setAgain(again + 1)} /> : !answers.loaded && <p role="status">{t('loading')}</p>}
      {answers.formChanged && <div className="notice" role="alert"><p>{t('forms.changed')}</p></div>}
      {answers.loaded && shown.length > 0 && <div className="form">{shown.map((f) => <Question key={f.id} field={f} of={answers} />)}</div>}
      {!closed && answers.error !== undefined && <ProblemNotice error={answers.error} retry={() => answers.save()} />}
      {recorded.length > 0 && <dl className="facts">{recorded.map((f) => <div key={f.id}><dt>{words(f.label)}</dt><dd><Value field={f} value={answers.saved(f.id)} /></dd></div>)}</dl>}
      {closed && unsaved.length > 0 && (
        <>
          <div className="notice" role="alert"><p>{t('visits.leftoverHelp')}</p></div>
          <dl className="facts">{unsaved.map((f) => <div key={f.id}><dt>{words(f.label)} <Status kind="bad">{t('visits.unsaved')}</Status></dt><dd><Value field={f} value={answers.value(f.id)} /><Button kind="other" onClick={() => { document.querySelector('h1')?.focus(); answers.useTheirs(f.id) }}>{t('visits.discard')}</Button></dd></div>)}</dl>
        </>
      )}
    </Panel>
  )
}

function Question({ field, of }: { field: FieldSetup; of: ReturnType<typeof answersOf> }) {
  const { t } = useText()
  const { id, kind } = field
  const state = of.stateOf(field)
  const mistake = of.mistake(field)
  const leaving = (e: FocusEvent) => e.currentTarget.contains(e.relatedTarget) || void of.leave(id)
  return (
    <div className={kind === 'longText' ? 'wide' : undefined} onBlur={leaving}>
      <OneField field={field} value={of.value(id)} error={mistake && t(mistake)} onChange={(value) => {
        of.type(id, value)
        if (kind === 'choice' || kind === 'yesNo') void of.leave(id) // there is nothing more to type
      }} />
      <p role="status">{state !== 'empty' && <Status kind={state === 'saved' ? 'ok' : state === 'saving' ? 'plain' : mistake || of.error ? 'bad' : 'warn'}>{t(`visits.${state}`)}</Status>}</p>
      {id in of.theirs && (
        <div className="notice" role="alert">
          <p>{t('forms.theirs')} <Value field={field} value={of.theirs[id]!} /></p>
          <div className="actions">
            <Button kind="other" onClick={() => of.useTheirs(id)}>{t('visits.useTheirs')}</Button>
            <Button kind="other" onClick={() => of.useMine(id)}>{t('visits.useMine')}</Button>
          </div>
        </div>
      )}
    </div>
  )
}
