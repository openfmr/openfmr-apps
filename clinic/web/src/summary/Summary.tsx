import { call, formatDateTime, Link, Panel, ProblemNotice, Status, useText } from '@openfmr/kit'
import { useEffect, useState, type ComponentType } from 'react'
import { AllergyLine } from '../medicines/AllergyLine'
import { CurrentMedicines } from '../medicines/Medicines'
import { useSetup } from '../setup/InUse'
import { clinicVitals, visitForm, type VisitFormSetup } from '../setup/visitForm'
import type { Part } from '../visits/draft'
import { Amount } from '../visits/rows'
import { wordsIn, type Names } from '../visits/setup'
import { vitalIn } from '../visits/vitals'
import './summary.css'
import { useWords } from './text'

type Where = { recorded?: string; visit?: string }
type Value = Part & Where
type Answer = {
  vitals: { last: Value; before?: Value; undated?: boolean }[]
  diagnoses: (Where & { text: string; times: number; over?: boolean; unsure?: boolean })[]
  moreDiagnoses?: boolean
  notes: (Where & { text: string; cut?: boolean; step?: Names })[]
  moreNotes?: boolean
  refused?: string[]
  unread?: string[]
  partial?: string[]
}

/** The parts, in their order. Each shows only what is recorded, and says so if there is nothing. */
const parts: { id: 'vitals' | 'diagnoses' | 'notes'; Show: ComponentType<{ of: Answer }> }[] = [
  { id: 'vitals', Show: Vitals },
  { id: 'diagnoses', Show: Diagnoses },
  { id: 'notes', Show: Notes },
]

export default function Summary({ patientId }: { patientId: string }) {
  const { t } = useText()
  const w = useWords()
  const [answer, setAnswer] = useState<Answer>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  useEffect(() => {
    const stop = new AbortController()
    setError(undefined)
    call<Answer>('GET', `/api/patients/${patientId}/summary`, undefined, stop.signal).then(
      setAnswer,
      (e) => stop.signal.aborted || setError(e),
    )
    return () => stop.abort()
  }, [patientId, again])
  return (
    <Panel title={w('title')}>
      <AllergyLine patientId={patientId} />
      <div className="parts"><h3>{w('medicines')}</h3><CurrentMedicines patientId={patientId} /></div>
      {error !== undefined ? <ProblemNotice error={error} retry={() => setAgain(again + 1)} /> : !answer ? <p>{t('loading')}</p> : (
        <div className="summary">
          {parts.map(({ id, Show }) => (
            <div key={id}>
              <h3>{w(id)}</h3>
              {answer.refused?.includes(id) ? <p>{w('refused')}</p> : answer[id].length > 0 ? <Show of={answer} /> : !answer.unread?.includes(id) && !answer.partial?.includes(id) && <p>{w('nothing')}</p>}
              {answer.unread?.includes(id) && <p>{w('unread')}</p>}
              {answer.partial?.includes(id) && <p>{w('partial')}</p>}
            </div>
          ))}
        </div>
      )}
    </Panel>
  )
}

/** When something was recorded. It leads to the visit, if there is one to open. */
function When({ of: { recorded, visit } }: { of: Where }) {
  const { language } = useText()
  const w = useWords()
  const when = recorded ? formatDateTime(recorded, language) : w('noDate')
  return visit ? <Link href={`/visits/${visit}`}>{when}</Link> : <>{when}</>
}

/** In the order of the clinic's visit form. What it hides shows too, because it was recorded. */
function Vitals({ of: { vitals } }: { of: Answer }) {
  const { t } = useText()
  const w = useWords()
  const { setup: form } = useSetup<VisitFormSetup>(visitForm)
  const order = clinicVitals(form)
  const place = (v: Value) => order.findIndex((o) => o.id === v.vital)
  const setup = { steps: [], vitals: order }
  const value = (v: Value) => <><div><Amount setup={setup} of={v} /></div><div className="hint"><When of={v} /></div></>
  return (
    <table role="table" className="table field-table summary-values" aria-label={w('vitals')}>
      <thead role="rowgroup"><tr role="row">{(['measured', 'last', 'before'] as const).map((h) => <th key={h} role="columnheader" scope="col">{w(h)}</th>)}</tr></thead>
      <tbody role="rowgroup">
        {[...vitals].sort((a, b) => place(a.last) - place(b.last)).map(({ last, before, undated }) => (
          <tr key={last.vital} role="row">
            <th role="rowheader" scope="row">{t(vitalIn(order, last.vital!).label)}</th>
            <td role="cell" data-heading={w('last')}>{value(last)}{undated && <div className="hint">{w('undated')}</div>}</td>
            <td role="cell" data-heading={before && w('before')}>{before && value(before)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Diagnoses({ of: { diagnoses, moreDiagnoses } }: { of: Answer }) {
  const w = useWords()
  return (
    <>
      <table className="table" aria-label={w('diagnoses')}>
        <thead><tr><th scope="col">{w('diagnosis')}</th><th scope="col">{w('recorded')}</th></tr></thead>
        <tbody>
          {diagnoses.map((d, i) => (
            <tr key={i}>
              <td><bdi>{d.text}</bdi>{d.over && <> <Status>{w('over')}</Status></>}{d.unsure && <> <Status kind="warn">{w('unsure')}</Status></>}</td>
              <td>{d.times > 1 && <>{w('times', { count: d.times })} </>}<When of={d} /></td>
            </tr>
          ))}
        </tbody>
      </table>
      {moreDiagnoses && <p>{w('moreDiagnoses')}</p>}
    </>
  )
}

function Notes({ of: { notes, moreNotes } }: { of: Answer }) {
  const { language } = useText()
  const w = useWords()
  return (
    <>
      {notes.map((n, i) => (
        <div key={i}>
          <p className="hint">{n.step && <><bdi>{wordsIn(n.step, language)}</bdi> · </>}<When of={n} /></p>
          <p className="summary-text" dir="auto">{n.text}{n.cut && '…'}</p>
          {n.cut && <p className="hint">{w('cut')} <Link href={`/visits/${n.visit}`}>{w('whole')}</Link></p>}
        </div>
      ))}
      {moreNotes && <p>{w('moreNotes')}</p>}
    </>
  )
}
