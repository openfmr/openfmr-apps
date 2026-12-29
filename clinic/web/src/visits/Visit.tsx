import { Button, formatDate, formatDateTime, Link, Page, Panel, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { closed, keepDraft, openDraft, type Draft, type Row, type VisitRecord } from './draft'
import { Amount, focusTitle, useVitalName, VisitState } from './rows'
import { stepsOf, wordsIn, type Setup } from './setup'
import { OtherSkips, StepPanel, useNames } from './steps'
import './visits.css'

export function Visit({ id, setup }: { id: string; setup: Setup }) {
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
  const { stepName, list } = useNames()
  const nameOf = (row: Row) => (row.vital ? vitalName(row).name : t(`visits.${row.kind}`))
  const over = closed(visit)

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
      draft.news = []
      draft.newSkips = []
      if (!draft.unsaved.length) await draft.load()
      const ready = !draft.unsaved.length && !draft.missing.length && !(draft.visit && closed(draft.visit))
      const finishing = sure && ready && !draft.news.length && !draft.newSkips.length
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
    unsaved.length ? t('visits.finishUnsaved', { names: list(unsaved.map(nameOf)) })
    : draft.missing.length ? t('visits.finishMissing', { names: list(draft.missing.map((m) => (typeof m === 'string' ? t(m) : stepName(m)))) })
    : '')
  const actions = over ? undefined : asking ? (
    <>
      <p id="visit-sure" className="hint">{t('visits.finishSure')}</p>
      <Button busy={busy} onClick={() => finish(true)} aria-describedby="visit-sure">{t('visits.finishYes')}</Button>
      <Button kind="other" autoFocus aria-describedby="visit-sure" onClick={() => setAsking(false)}>{t('visits.finishNo')}</Button>
    </>
  ) : <Button id="visit-finish" busy={busy} onClick={() => finish(false)}>{t('visits.finish')}</Button>

  const { patient, workflow } = visit
  const steps = stepsOf(draft.steps)
  const news = [...draft.news.map(nameOf), ...draft.newSkips.map((k) => stepName(steps.find((s) => s.id === k.step) ?? k))]
  return (
    <Page title={t('visits.one')} tab={t('visits.one')} back={back} actions={actions}>
      {blocked && <div className="notice" role="alert"><p>{blocked}</p></div>}
      {error !== undefined && <ProblemNotice error={error} retry={() => finish(false)} />}
      {news.length > 0 && !busy && <div className="notice" role="alert"><p>{t('visits.news', { names: list(news) })}</p></div>}
      {visit.workflowProblem && <div className="notice" role="status"><p>{t('visits.workflowProblem')}</p></div>}
      {children}
      <dl className="facts">
        <div><dt>{t('visits.patient')}</dt><dd><Link href={back.href}><bdi>{patient.name || t('patients.noName')}</bdi></Link></dd></div>
        {patient.birthDate && <div><dt>{t('visits.birthDate')}</dt><dd>{formatDate(patient.birthDate, language)}</dd></div>}
        {patient.gender && <div><dt>{t('visits.gender')}</dt><dd>{t(`gender.${patient.gender}`)}</dd></div>}
        {workflow?.names && <div><dt>{t('visits.type')}</dt><dd><bdi>{wordsIn(workflow.names, language)}</bdi></dd></div>}
        <div><dt>{t('visits.started')}</dt><dd>{formatDateTime(visit.started, language)}</dd></div>
        {visit.ended && <div><dt>{t('visits.ended')}</dt><dd>{formatDateTime(visit.ended, language)}</dd></div>}
        <div><dt>{t('visits.state')}</dt><dd><span role="status"><VisitState visit={visit} /></span></dd></div>
      </dl>
      {over && unsaved.length > 0 && <Leftover draft={draft} rows={unsaved} nameOf={nameOf} />}
      {steps.map((step) => <StepPanel key={step.id} draft={draft} step={step} over={over} />)}
      <OtherSkips skips={visit.skipped?.filter((k) => !steps.some((s) => s.id === k.step && !s.hidden))} />
    </Page>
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
