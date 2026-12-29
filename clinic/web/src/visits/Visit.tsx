import { Button, formatDate, formatDateTime, Link, Page, Panel, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { AnswersInVisit } from '../forms/AnswersInVisit'
import { useWords } from '../forms/useWords'
import { answersOf } from '../forms/visitAnswers'
import { WithVisitForm } from '../forms/WithVisitForm'
import { closed, keepDraft, kindOf, openDraft, type Draft, type Row, type VisitRecord } from './draft'
import { Amount, focusTitle, TextRow, useVitalName, VisitState, VitalRow } from './rows'
import { stepLabel, stepsOf, type Setup, type Step } from './setup'
import './visits.css'

export function Visit({ id, setup }: { id: string; setup: Setup }) {
  return <WithVisitForm visitId={id}>{(vitals) => <OpenVisit id={id} setup={{ ...setup, vitals }} />}</WithVisitForm>
}

function OpenVisit({ id, setup }: { id: string; setup: Setup }) {
  const { t } = useText()
  const [draft] = useState(() => openDraft(id, setup))
  const [returned, setReturned] = useState(draft.returned)
  // What is typed may be shown only after the server has let this login open the visit.
  const [opened, setOpened] = useState(false)
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  useSyncExternalStore(draft.subscribe, draft.snapshot)

  useEffect(() => keepDraft(draft), [draft])
  useEffect(() => {
    const stop = new AbortController()
    draft.load(stop.signal).then(
      () => { setOpened(true); setError(undefined) },
      (e) => { if (!stop.signal.aborted) setError(e) },
    )
    return () => stop.abort()
  }, [draft, again])

  const visit = opened ? draft.visit : undefined
  const back = visit && { href: `/patients/${visit.patient.id}`, label: t('patients.one') }
  if (!visit) {
    return (
      <Page title={t('visits.one')} tab={t('visits.one')}>
        {error === undefined ? <p role="status">{t('loading')}</p> : <ProblemNotice error={error} retry={() => setAgain(again + 1)} />}
      </Page>
    )
  }
  return (
    <VisitPage draft={draft} visit={visit} back={back!}>
      {returned && draft.unsaved.length > 0 && !closed(visit) && (
        <div className="notice" role="alert">
          <p>{t('visits.returned')}</p>
          <Button kind="other" onClick={() => { focusTitle(); setReturned(false); void draft.saveAll() }}>{t('visits.saveNow')}</Button>
        </div>
      )}
    </VisitPage>
  )
}

function VisitPage({ draft, visit, back, children }: { draft: Draft; visit: VisitRecord; back: { href: string; label: string }; children: React.ReactNode }) {
  const { t, language } = useText()
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [tried, setTried] = useState(false)
  const [error, setError] = useState<unknown>()
  const vitalName = useVitalName(draft)
  const nameOf = (row: Row) => (row.vital ? vitalName(row).name : t(`visits.${row.kind}`))
  const over = closed(visit)
  const words = useWords()
  const own = answersOf(visit.id) // the clinic's own questions
  useSyncExternalStore(own.subscribe, own.snapshot)

  // The buttons in the toolbar change places, so the focus must be led to the right one.
  const before = useRef({ asking, over })
  useEffect(() => {
    if (over && !before.current.over && before.current.asking) focusTitle()
    else if (!over && before.current.asking && !asking) document.getElementById('visit-finish')?.focus()
    before.current = { asking, over }
  }, [asking, over])

  /**
   * Saves what is left, then looks for what colleagues recorded. Finishes only when nothing is
   * missing, and the user said yes after seeing all of it.
   */
  async function finish(sure: boolean) {
    setBusy(true)
    setError(undefined)
    setTried(true)
    try {
      await draft.saveAll()
      await own.saveAll()
      draft.news = []
      if (!draft.unsaved.length) await draft.load()
      const ready = !draft.unsaved.length && !draft.missing.length && !own.missing.length && !(draft.visit && closed(draft.visit))
      const finishing = sure && ready && !draft.news.length
      if (finishing) await draft.finish()
      setAsking(ready && !finishing)
    } catch (e) {
      setError(e)
      setAsking(false)
    } finally {
      setBusy(false)
    }
  }

  const unsaved = draft.unsaved
  const blocked = !busy && tried && !over && (
    unsaved.length ? t('visits.finishUnsaved', { names: names(unsaved.map(nameOf), language) })
    : draft.missing.length + own.missing.length ? t('visits.finishMissing', { names: names([...draft.missing.map((k) => t(k)), ...own.missing.map(words)], language) })
    : '')
  const actions = over ? undefined : asking ? (
    <>
      <p id="visit-sure" className="hint">{t('visits.finishSure')}</p>
      <Button busy={busy} onClick={() => finish(true)} aria-describedby="visit-sure">{t('visits.finishYes')}</Button>
      <Button kind="other" autoFocus aria-describedby="visit-sure" onClick={() => setAsking(false)}>{t('visits.finishNo')}</Button>
    </>
  ) : <Button id="visit-finish" busy={busy} onClick={() => finish(false)}>{t('visits.finish')}</Button>

  const { patient } = visit
  return (
    <Page title={t('visits.one')} tab={t('visits.one')} back={back} actions={actions}>
      {blocked && <div className="notice" role="alert"><p>{blocked}</p></div>}
      {error !== undefined && <ProblemNotice error={error} retry={() => finish(false)} />}
      {draft.news.length > 0 && !busy && <div className="notice" role="alert"><p>{t('visits.news', { names: names(draft.news.map(nameOf), language) })}</p></div>}
      {children}
      <dl className="facts">
        <div><dt>{t('visits.patient')}</dt><dd><Link href={back.href}><bdi>{patient.name || t('patients.noName')}</bdi></Link></dd></div>
        {patient.birthDate && <div><dt>{t('visits.birthDate')}</dt><dd>{formatDate(patient.birthDate, language)}</dd></div>}
        {patient.gender && <div><dt>{t('visits.gender')}</dt><dd>{t(`gender.${patient.gender}`)}</dd></div>}
        <div><dt>{t('visits.started')}</dt><dd>{formatDateTime(visit.started, language)}</dd></div>
        {visit.ended && <div><dt>{t('visits.ended')}</dt><dd>{formatDateTime(visit.ended, language)}</dd></div>}
        <div><dt>{t('visits.state')}</dt><dd><span role="status"><VisitState visit={visit} /></span></dd></div>
      </dl>
      {over && unsaved.length > 0 && <Leftover draft={draft} rows={unsaved} nameOf={nameOf} />}
      {stepsOf(draft.setup).map((step) => over
        ? <Recorded key={step.id} draft={draft} step={step} />
        : <Editable key={step.id} draft={draft} step={step} />)}
      <AnswersInVisit visitId={visit.id} closed={over} onChanged={() => draft.load().catch(() => {})} />
    </Page>
  )
}

const names = (list: string[], language: string) => new Intl.ListFormat(language, { type: 'conjunction' }).format([...new Set(list)])

function Editable({ draft, step }: { draft: Draft; step: Step }) {
  const { t } = useText()
  const kind = kindOf[step.id]
  const title = t(stepLabel(step))
  const rows = draft.rows.filter((r) => r.kind === kind)
  if (step.hidden && !rows.length) return null
  if (kind === 'vital') {
    return (
      <Panel title={title}>
        <table className="table visit-vitals" aria-label={title}>
          <thead><tr>{['visits.measured', 'visits.value', 'visits.savedHeading'].map((k) => <th key={k} scope="col">{t(k)}</th>)}</tr></thead>
          <tbody>{rows.map((r) => <VitalRow key={r.id} draft={draft} row={r} />)}</tbody>
        </table>
      </Panel>
    )
  }
  const canAdd = !step.hidden && rows.every((r) => draft.stateOf(r) !== 'empty')
  return (
    <Panel title={title} actions={canAdd && <Button kind="other" onClick={() => draft.add(kind)}>{t(`visits.add.${kind}`)}</Button>}>
      {rows.map((r) => <TextRow key={r.id} draft={draft} row={r} />)}
    </Panel>
  )
}

function Recorded({ draft, step }: { draft: Draft; step: Step }) {
  const { t } = useText()
  const vitalName = useVitalName(draft)
  const title = t(stepLabel(step))
  const rows = draft.rows.filter((r) => r.kind === kindOf[step.id] && r.saved)
  const parts = rows.map((r) => r.saved!)
  if (step.hidden && !parts.length) return null
  return (
    <Panel title={title}>
      {!parts.length && <p>{t('visits.nothing')}</p>}
      {parts.length > 0 && step.id === 'vitals' && (
        <table className="table" aria-label={title}>
          <thead><tr>{['visits.measured', 'visits.value'].map((k) => <th key={k} scope="col">{t(k)}</th>)}</tr></thead>
          <tbody>
            {rows.map((r) => {
              const { name, time } = vitalName(r)
              return <tr key={r.id}><th scope="row">{name}{time && <> <span className="hint">{time}</span></>}</th><td><Amount setup={draft.setup} of={r.saved!} /></td></tr>
            })}
          </tbody>
        </table>
      )}
      {step.id !== 'vitals' && parts.map((p) => <p key={p.id} className="visit-text" dir="auto">{p.text}</p>)}
    </Panel>
  )
}

/** Someone finished the visit while things were typed. They can't be saved any more, but stay readable. */
function Leftover({ draft, rows, nameOf }: { draft: Draft; rows: Row[]; nameOf: (row: Row) => string }) {
  const { t } = useText()
  return (
    <Panel title={t('visits.leftover')}>
      <div className="notice" role="alert"><p>{t('visits.leftoverHelp')}</p></div>
      {rows.map((r) => (
        <div key={r.id} className="visit-line">
          <div>
            <h3>{nameOf(r)}</h3>
            {r.vital ? <p><Amount setup={draft.setup} of={{ ...r.typed, vital: r.vital }} /></p> : <p className="visit-text" dir="auto">{r.typed.text}</p>}
          </div>
          <Button kind="other" onClick={() => { focusTitle(); draft.discard(r) }}>{t('visits.discard')}</Button>
        </div>
      ))}
    </Panel>
  )
}
