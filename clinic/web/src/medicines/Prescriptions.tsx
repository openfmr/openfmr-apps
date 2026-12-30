import { Button, Field, LongField, Problem, ProblemNotice, useMistakes, useText } from '@openfmr/kit'
import { useEffect, useId, useRef, useState } from 'react'
import { digits } from '../forms/values'
import { send, type Draft, type Prescribing } from '../visits/draft'
import type { Step } from '../visits/setup'
import { AllergyLine, Danger, useAllergyName } from './AllergyLine'
import { Compared, MedicineTable } from './Medicines'
import { allergiesOf, prescriptionsOf, reload, useShared, type Known, type Prescribed, type Prescription } from './shared'
import './text'

const units = { d: 'day', wk: 'week', mo: 'month' } as const
type Unit = keyof typeof units

/** What is prescribed in a step of a visit, and the way to prescribe. */
export function Prescriptions({ draft, step, may }: { draft: Draft; step: Step; /** The step has begun, and the visit goes on. */ may: boolean }) {
  const { t } = useText()
  const patientId = draft.visit!.patient.id
  const address = prescriptionsOf(patientId)
  const { value, error } = useShared<Prescribed>(address)
  // Whenever the visit was read again, a colleague may have changed these too.
  const { visit } = draft
  const first = useRef(true)
  useEffect(() => {
    if (!first.current) void Promise.all([reload(address), reload(allergiesOf(patientId))])
    first.current = false
  }, [visit])

  const rows = draft.rowsOf(step, 'prescriptions').filter((r) => r.saved)
  const known = value?.prescriptions.filter((p) => rows.some((r) => r.id === p.id)) ?? []
  const absent = rows.filter((r) => !known.some((p) => p.id === r.id))
  const coming = absent.length > 0 && error === undefined && !value?.partial
  // If more can't be read, the names still show.
  const items: Prescription[] = [...known, ...(coming ? [] : absent).map((r) => ({ id: r.id, medicine: r.saved!.text ?? '', recorded: r.saved!.recorded, by: r.saved!.by, howUnread: true, unchecked: true }))]
  const writing = draft.prescribing.get(step.id)
  const button = `prescribe-${step.id}`
  return (
    <>
      {error !== undefined && <ProblemNotice error={error} retry={() => reload(address)} />}
      {items.length > 0 && <><MedicineTable patientId={patientId} items={items} maySave={value?.maySave} onStop={(id) => draft.prescribed.add(id)} /><Compared /></>}
      {coming ? <p>{t('loading')}</p> : !items.length && !(writing && may) && <p>{t('visits.nothing')}</p>}
      {may && value?.maySave && !writing && (
        <div className="actions">
          <Button id={button} kind="other" onClick={() => draft.setPrescribing(step.id, { id: crypto.randomUUID(), medicine: '', amount: '', often: '', longValue: '', longUnit: 'd', note: '', warned: [], reason: '' })}>{t('medicines.prescribe')}</Button>
        </div>
      )}
      {may && writing && <Prescribe draft={draft} step={step} writing={writing} patientId={patientId} onClose={() => setTimeout(() => document.getElementById(button)?.focus())} />}
    </>
  )
}

function Prescribe({ draft, step, writing, patientId, onClose }: { draft: Draft; step: Step; writing: Prescribing; patientId: string; onClose: () => void }) {
  const { t, language } = useText()
  const id = useId()
  const nameOf = useAllergyName()
  const { value: known } = useShared<Known>(allergiesOf(patientId))
  const [asked, setAsked] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const box = useRef<HTMLFormElement>(null)
  const mistake = useMistakes(error)
  const { warned, unsure } = writing
  const locked = busy || !!unsure
  // How to take it is asked for once. Whoever prescribes can go on without it, with a button of its own.
  const [dose, setDose] = useState<'asked' | 'without'>()
  const noDose = !writing.amount.trim() || !writing.often.trim()
  useEffect(() => box.current?.querySelector('input')?.focus(), [])
  const warning = warned.join()
  useEffect(() => { if (warning) box.current?.querySelector<HTMLElement>('[data-reason]')?.focus() }, [warning])

  const change = (some: Partial<Prescribing>) => draft.setPrescribing(step.id, { ...writing, ...some })
  const set = (some: Partial<Prescribing>) => locked || change(some)
  const long = (value: string, unit: Unit) => new Intl.NumberFormat(language, { style: 'unit', unit: units[unit], unitDisplay: 'long' }).format(Number(value))
  const unitWord = (unit: Unit) => new Intl.NumberFormat(language, { style: 'unit', unit: units[unit], unitDisplay: 'long' }).formatToParts(3).filter((p) => p.type === 'unit').map((p) => p.value).join('')
  const rest = draft.steps.some((s) => s.rest && s.id === step.id)

  function close() {
    draft.setPrescribing(step.id)
    onClose()
    if (unsure) void draft.load().catch(() => {}) // it may have been saved
  }
  async function prescribe(without = dose === 'without') {
    setAsked(true)
    if (busy || !writing.medicine.trim() || (warned.length && !writing.reason.trim())) return void box.current?.querySelector<HTMLElement>(writing.medicine.trim() ? '[data-reason]' : 'input')?.focus()
    if (noDose && !without && !unsure) {
      setDose('asked')
      return void [...box.current!.querySelectorAll<HTMLInputElement>('[data-dose]')].find((i) => !i.value.trim())?.focus()
    }
    if (without) setDose('without')
    const body = unsure ?? {
      medicine: writing.medicine, amount: writing.amount, often: writing.often, note: writing.note, step: rest ? '' : step.id,
      ...(Number(writing.longValue) > 0 && { long: long(writing.longValue, writing.longUnit), longValue: String(Number(writing.longValue)), longUnit: writing.longUnit }),
      ...(warned.length && { despite: warned, despiteReason: writing.reason }),
    }
    setBusy(true)
    setError(undefined)
    draft.prescribed.add(writing.id)
    try {
      await send<Prescription>('PUT', `/api/visits/${draft.id}/prescriptions/${writing.id}`, body)
      // It is saved. The list also says whether an allergy fits that a colleague recorded meanwhile.
      draft.setPrescribing(step.id)
      onClose()
      await draft.load().catch(() => reload(prescriptionsOf(patientId)))
      return
    } catch (e) {
      const code = e instanceof Problem ? e.code : ''
      if (code === 'allergy_matches') {
        await reload(allergiesOf(patientId))
        change({ unsure: undefined, warned: [...new Set([...warned, ...(e as Problem).fields.map((f) => f.name)])] })
        setAsked(false)
      } else {
        setError(e)
        change({ unsure: ['offline', 'engine_unreachable', 'internal', 'login_needed', ''].includes(code) ? (code === 'login_needed' ? unsure : body) : undefined })
        if (code === 'changed_by_someone_else') await draft.load().catch(() => {})
      }
    }
    setBusy(false)
  }

  const waits = error instanceof Problem && error.code === 'invalid' && error.fields.some((f) => f.name === 'step')
  const field = (name: 'medicine' | 'amount' | 'often', more = {}) => (
    <Field label={t(`medicines.${name}`)} hint={t(`medicines.${name}Hint`)} maxLength={200} autoComplete="off" readOnly={locked} value={writing[name]} error={mistake(name)} onChange={(e) => set({ [name]: e.target.value })} {...more} />
  )
  return (
    <form ref={box} className="form" noValidate aria-label={t('medicines.prescribe')} onSubmit={(e) => { e.preventDefault(); void prescribe() }}>
      <div className="wide"><AllergyLine patientId={patientId} /></div>
      {field('medicine', { 'aria-required': true,
        // Another medicine needs another look.
        onChange: (e: { target: { value: string } }) => { setDose(undefined); set({ medicine: e.target.value, warned: [], reason: '' }) }, ...(asked && !writing.medicine.trim() && { error: t('medicines.medicineNeeded') }) })}
      {field('amount', { 'data-dose': '' })}
      {field('often', { 'data-dose': '' })}
      <div className="field">
        <label htmlFor={id}>{t('medicines.long')}</label>
        <p className="hint" id={`${id}-hint`}>{t('medicines.longHint')}</p>
        <div className="visit-pair">
          <span className="visit-numbers"><input id={id} inputMode="numeric" autoComplete="off" size={3} maxLength={3} readOnly={locked} aria-describedby={`${id}-hint`} value={writing.longValue} onChange={(e) => set({ longValue: digits(e.target.value) })} /></span>
          <select aria-label={t('medicines.longUnit')} disabled={locked} value={writing.longUnit} onChange={(e) => set({ longUnit: e.target.value as Unit })}>
            {(Object.keys(units) as Unit[]).map((u) => <option key={u} value={u}>{unitWord(u)}</option>)}
          </select>
        </div>
      </div>
      <div className="wide"><LongField label={t('medicines.note')} rows={2} maxLength={1000} readOnly={locked} value={writing.note} error={mistake('note')} onChange={(e) => set({ note: e.target.value })} /></div>
      <div className="wide"><Compared /></div>
      {warned.length > 0 && (
        <div className="wide visit-part">
          <div className="notice" role="alert">
            <div>
              {warned.includes('unread') && <p>{t('medicines.warnUnread')}</p>}
              {warned.some((w) => w !== 'unread') && <p>{t('medicines.warn')}</p>}
              {warned.filter((w) => w !== 'unread').map((w) => {
                const allergy = known?.allergies.find((a) => a.id === w)
                return <p key={w}><strong><bdi>{nameOf(allergy)}</bdi></strong>{allergy?.reaction && <> (<bdi>{allergy.reaction}</bdi>)</>}{allergy && <Danger of={allergy} />}</p>
              })}
            </div>
          </div>
          <Field data-reason="" label={t('medicines.reason')} hint={t('medicines.reasonHint')} aria-required maxLength={500} autoComplete="off" readOnly={locked} value={writing.reason}
            error={asked && !writing.reason.trim() ? t('medicines.reasonNeeded') : mistake('despiteReason')} onChange={(e) => set({ reason: e.target.value })} />
        </div>
      )}
      {dose === 'asked' && noDose && !unsure && <div className="wide"><div className="notice" role="alert"><p>{t('medicines.doseMissing')}</p></div></div>}
      {error !== undefined && (waits ? <div className="notice" role="alert"><p>{t('visits.stepWaits')}</p></div> : <ProblemNotice error={error} />)}
      {unsure && !busy && <p className="wide">{t('medicines.unsure')}</p>}
      <div className="actions">
        <Button type="submit" busy={busy}>{t(unsure ? 'tryAgain' : warned.length ? 'medicines.prescribeAnyway' : 'medicines.prescribeNow')}</Button>
        {dose === 'asked' && noDose && !unsure && <Button kind="other" disabled={busy} onClick={() => void prescribe(true)}>{t('medicines.withoutDose')}</Button>}
        <Button kind="other" disabled={busy} onClick={close}>{t(warned.length ? 'medicines.dontPrescribe' : 'medicines.cancel')}</Button>
      </div>
    </form>
  )
}
