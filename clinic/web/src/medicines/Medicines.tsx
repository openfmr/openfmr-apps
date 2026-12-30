import { Button, call, Field, Problem, ProblemNotice, Status, useMistakes, useText } from '@openfmr/kit'
import { useState } from 'react'
import { useAllergyName, Who } from './AllergyLine'
import { prescriptionsOf, reload, useShared, type Prescribed, type Prescription } from './shared'
import './text'

const mayGoOn = (p: Prescription) => p.state !== 'stopped' && p.state !== 'finished'

/** What the comparison with allergies can't do. It stands next to every prescription. */
export function Compared() {
  const { t } = useText()
  return <p className="hint">{t('medicines.compared')}</p>
}

/** Prescriptions, with what must not be overlooked about each, and the way to stop it. */
export function MedicineTable({ patientId, items, maySave, onStop }: { patientId: string; items: Prescription[]; maySave?: boolean; onStop?: (id: string) => void }) {
  const { t, language } = useText()
  const nameOf = useAllergyName()
  const [stopping, setStopping] = useState('')
  const list = (names: string[]) => new Intl.ListFormat(language, { type: 'conjunction' }).format(names.map((to) => `\u2068${nameOf({ to })}\u2069`))
  const columns = maySave && items.some((p) => p.version && mayGoOn(p) && p.state !== 'forbidden') ? 4 : 3
  const nameFor = (p: Prescription) => p.medicine || t('medicines.unnamedMedicine')
  return (
    <>
      <table role="table" className="table field-table" aria-label={t('medicines.medicines')}>
        <thead role="rowgroup"><tr role="row">{['medicine', 'how', 'prescribed', 'stop'].slice(0, columns).map((h) => <th key={h} role="columnheader" scope="col">{t(`medicines.${h}`)}</th>)}</tr></thead>
        <tbody role="rowgroup">
          {items.map((p) => (
            <tr key={p.id} role="row">
              <th role="rowheader" scope="row">
                <bdi className="visit-name">{nameFor(p)}</bdi>
                {p.state && p.state !== 'active' && <> <Status kind={p.state === 'forbidden' ? 'bad' : p.state === 'unclear' ? 'warn' : 'plain'}>{t(`medicines.state.${p.state}`)}</Status></>}
                {!!p.matches?.length && <p className="mistake" role="alert">{t('medicines.matchesNow', { names: list(p.matches) })}</p>}
                {p.unchecked && <p className="mistake">{t('medicines.unchecked')}</p>}
                {p.state === 'stopped' && <p className="hint">{p.stopReason ? <>{t('medicines.stoppedWhy')} <bdi>{p.stopReason}</bdi></> : null} <Who at={p.stopped} by={p.stoppedBy} /></p>}
                {p.despiteReason && <p className="hint">{p.despite?.length ? t('medicines.despite', { names: list(p.despite) }) : t('medicines.despiteUnread')} <bdi>{p.despiteReason}</bdi></p>}
              </th>
              <td role="cell">
                <div>
                  {p.how && <p className="visit-text" dir="auto">{p.how}</p>}
                  {p.howUnread && <p>{t('medicines.howUnread')}</p>}
                  {p.note && <p className="hint visit-text" dir="auto">{p.note}</p>}
                  {!p.how && !p.howUnread && !p.note && <p className="hint">{t('medicines.howNone')}</p>}
                </div>
              </td>
              <td role="cell"><span className="hint"><Who at={p.recorded} by={p.by} /></span></td>
              {columns === 4 && <td role="cell">{p.version && mayGoOn(p) && p.state !== 'forbidden' && <Button id={`stop-${p.id}`} kind="other" aria-label={t('medicines.stopOne', { name: nameFor(p) })} onClick={() => setStopping(p.id)}>{t('medicines.stop')}</Button>}</td>}
            </tr>
          ))}
        </tbody>
      </table>
      {items.filter((p) => p.id === stopping && mayGoOn(p)).map((p) => <StopForm key={p.id} name={nameFor(p)} prescription={p} address={prescriptionsOf(patientId)} onStop={onStop} onClose={() => {
        setStopping('')
        setTimeout(() => (document.getElementById(`stop-${p.id}`) ?? document.querySelector('h1'))?.focus())
      }} />)}
    </>
  )
}

function StopForm({ name, prescription, address, onStop, onClose }: { name: string; prescription: Prescription; address: string; onStop?: (id: string) => void; onClose: () => void }) {
  const { t } = useText()
  const [reason, setReason] = useState('')
  const [asked, setAsked] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const mistake = useMistakes(error)
  async function stop() {
    setAsked(true)
    if (!reason.trim() || busy) return
    setBusy(true)
    setError(undefined)
    try {
      onStop?.(prescription.id)
      await call('POST', `${address}/${prescription.id}/stop`, { reason, version: prescription.version })
      await reload(address)
      onClose()
    } catch (e) {
      setError(e)
      setBusy(false)
      if (e instanceof Problem && e.code === 'changed_by_someone_else') void reload(address)
    }
  }
  return (
    <form className="visit-part" noValidate aria-label={t('medicines.stopOne', { name })} onSubmit={(e) => { e.preventDefault(); void stop() }}>
      <Field label={t('medicines.stopReason', { name: `\u2068${name}\u2069` })} hint={t('medicines.stopHint')} error={asked && !reason.trim() ? t('medicines.reasonNeeded') : mistake('reason')} aria-required autoFocus maxLength={500} autoComplete="off" readOnly={busy}
        value={reason} onChange={(e) => setReason(e.target.value)} />
      {error !== undefined && <ProblemNotice error={error} />}
      <div className="actions">
        <Button type="submit" busy={busy}>{t('medicines.stopNow')}</Button>
        <Button kind="other" disabled={busy} onClick={onClose}>{t('medicines.cancel')}</Button>
      </div>
    </form>
  )
}

/** What a patient is prescribed now. What is over or was stopped shows if somebody asks for it. */
export function CurrentMedicines({ patientId }: { patientId: string }) {
  const { t } = useText()
  const address = prescriptionsOf(patientId)
  const { value, error } = useShared<Prescribed>(address)
  const [all, setAll] = useState(false)
  if (error !== undefined) return error instanceof Problem && error.code === 'not_allowed' ? <p>{t('visits.notAllowed')}</p> : <ProblemNotice error={error} retry={() => reload(address)} />
  if (!value) return <p>{t('loading')}</p>
  const { prescriptions, maySave, partial } = value
  const now = prescriptions.filter(mayGoOn)
  const earlier = prescriptions.length - now.length
  return (
    <>
      {partial && <p>{t('medicines.partial')}</p>}
      {!now.length && !partial && <p>{t('medicines.noneNow')}</p>}
      {(all ? prescriptions : now).length > 0 && <><MedicineTable patientId={patientId} items={all ? [...now, ...prescriptions.filter((p) => !mayGoOn(p))] : now} maySave={maySave} /><Compared /></>}
      {earlier > 0 && <div className="actions"><Button kind="other" aria-expanded={all} onClick={() => setAll(!all)}>{t(all ? 'medicines.hideEarlier' : 'medicines.showEarlier', { count: earlier })}</Button></div>}
    </>
  )
}
