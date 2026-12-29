import { Button, formatDate, formatDateTime, Link, Page, Panel, ProblemNotice, Status, useText } from '@openfmr/kit'
import { useEffect, useState, useSyncExternalStore } from 'react'
import { keepDraft, kindOf, openDraft, type Draft, type Row, type VisitRecord } from './draft'
import { TextRow, VitalRow } from './rows'
import { stepsOf, unitsOf, vitalIn, type Setup, type Step } from './setup'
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
      {returned && draft.unsaved.length > 0 && !visit.finished && (
        <div className="notice" role="alert">
          <p>{t('visits.returned')}</p>
          <Button kind="other" onClick={() => { setReturned(false); void draft.saveAll() }}>{t('visits.saveNow')}</Button>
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
  const nameOf = (row: Row) => t(row.vital ? vitalIn(draft.setup, row.vital).label : `visits.${row.kind}`)

  /** Saves what is left first. Finishes only when nothing is missing and the user said yes. */
  async function finish(sure: boolean) {
    setBusy(true)
    setError(undefined)
    setTried(true)
    await draft.saveAll()
    const ready = !draft.unsaved.length && !draft.missing.length
    try {
      if (sure && ready) await draft.finish()
      setAsking(ready && !sure)
    } catch (e) {
      setError(e)
      setAsking(false)
    } finally {
      setBusy(false)
    }
  }

  const unsaved = draft.unsaved
  const blocked = !busy && tried && !visit.finished && (
    unsaved.length ? t('visits.finishUnsaved', { names: names(unsaved.map(nameOf), language) })
    : draft.missing.length ? t('visits.finishMissing', { names: names(draft.missing.map((k) => t(k)), language) })
    : '')
  const actions = visit.finished ? undefined : asking ? (
    <>
      <p id="visit-sure" className="hint">{t('visits.finishSure')}</p>
      <Button busy={busy} onClick={() => finish(true)} aria-describedby="visit-sure">{t('visits.finishYes')}</Button>
      <Button kind="other" autoFocus aria-describedby="visit-sure" onClick={() => setAsking(false)}>{t('visits.finishNo')}</Button>
    </>
  ) : <Button busy={busy} onClick={() => finish(false)}>{t('visits.finish')}</Button>

  const { patient } = visit
  return (
    <Page title={t('visits.one')} tab={t('visits.one')} back={back} actions={actions}>
      {blocked && <div className="notice" role="alert"><p>{blocked}</p></div>}
      {error !== undefined && <ProblemNotice error={error} retry={() => finish(true)} />}
      {children}
      <dl className="facts">
        <div><dt>{t('visits.patient')}</dt><dd><Link href={back.href}><bdi>{patient.name || t('patients.noName')}</bdi></Link></dd></div>
        {patient.birthDate && <div><dt>{t('visits.birthDate')}</dt><dd>{formatDate(patient.birthDate, language)}</dd></div>}
        {patient.gender && <div><dt>{t('visits.gender')}</dt><dd>{t(`gender.${patient.gender}`)}</dd></div>}
        <div><dt>{t('visits.started')}</dt><dd>{formatDateTime(visit.started, language)}</dd></div>
        {visit.ended && <div><dt>{t('visits.ended')}</dt><dd>{formatDateTime(visit.ended, language)}</dd></div>}
        <div><dt>{t('visits.state')}</dt><dd><span role="status"><Status kind={visit.finished ? 'plain' : 'warn'}>{t(visit.finished ? 'visits.finished' : 'visits.unfinished')}</Status></span></dd></div>
      </dl>
      {visit.finished && unsaved.length > 0 && <Leftover draft={draft} rows={unsaved} nameOf={nameOf} />}
      {stepsOf(draft.setup).map((step) => visit.finished
        ? <Recorded key={step.id} draft={draft} step={step} />
        : <Editable key={step.id} draft={draft} step={step} />)}
    </Page>
  )
}

const names = (list: string[], language: string) => new Intl.ListFormat(language, { type: 'conjunction' }).format([...new Set(list)])

function Editable({ draft, step }: { draft: Draft; step: Step }) {
  const { t } = useText()
  const kind = kindOf[step.id]
  const rows = draft.rows.filter((r) => r.kind === kind)
  if (step.hidden && !rows.length) return null
  if (kind === 'vital') {
    return (
      <Panel title={t('visits.vitals')}>
        <table className="table visit-vitals" aria-label={t('visits.vitals')}>
          <thead><tr>{['visits.measured', 'visits.value', 'visits.savedHeading'].map((k) => <th key={k} scope="col">{t(k)}</th>)}</tr></thead>
          <tbody>{rows.map((r) => <VitalRow key={r.id} draft={draft} row={r} />)}</tbody>
        </table>
      </Panel>
    )
  }
  const canAdd = !step.hidden && rows.every((r) => draft.stateOf(r) !== 'empty')
  return (
    <Panel title={t(`visits.${step.id}`)} actions={canAdd && <Button kind="other" onClick={() => draft.add(kind)}>{t(`visits.add.${kind}`)}</Button>}>
      {rows.map((r) => <TextRow key={r.id} draft={draft} row={r} />)}
    </Panel>
  )
}

function Recorded({ draft, step }: { draft: Draft; step: Step }) {
  const { t } = useText()
  const parts = draft.rows.flatMap((r) => (r.kind === kindOf[step.id] && r.saved ? [r.saved] : []))
  if (step.hidden && !parts.length) return null
  return (
    <Panel title={t(`visits.${step.id}`)}>
      {!parts.length && <p>{t('visits.nothing')}</p>}
      {parts.length > 0 && step.id === 'vitals' && (
        <table className="table" aria-label={t('visits.vitals')}>
          <thead><tr>{['visits.measured', 'visits.value'].map((k) => <th key={k} scope="col">{t(k)}</th>)}</tr></thead>
          <tbody>
            {parts.map((p) => (
              <tr key={p.id}><th scope="row">{t(vitalIn(draft.setup, p.vital!).label)}</th><td><Amount draft={draft} of={{ ...p, vital: p.vital! }} /></td></tr>
            ))}
          </tbody>
        </table>
      )}
      {step.id !== 'vitals' && parts.map((p) => <p key={p.id} className="visit-text" dir="auto">{p.text}</p>)}
    </Panel>
  )
}

function Amount({ draft, of }: { draft: Draft; of: { vital: string; value?: string; lowerValue?: string; unit?: string } }) {
  const { t, has } = useText()
  const unit = unitsOf(vitalIn(draft.setup, of.vital), of.unit ?? '').find((u) => u.code === of.unit)?.label ?? of.unit
  return <><bdi dir="ltr">{of.value}{of.lowerValue && ` / ${of.lowerValue}`}</bdi> <bdi>{has(`visits.unit.${of.unit}`) ? t(`visits.unit.${of.unit}`) : unit}</bdi></>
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
            {r.vital ? <p><Amount draft={draft} of={{ ...r.typed, vital: r.vital }} /></p> : <p className="visit-text" dir="auto">{r.typed.text}</p>}
          </div>
          <Button kind="other" onClick={() => draft.discard(r)}>{t('visits.discard')}</Button>
        </div>
      ))}
    </Panel>
  )
}
