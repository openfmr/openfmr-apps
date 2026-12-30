import { Button, call, Choice, Field, Panel, Problem, ProblemNotice, Status, useMistakes, useText, useUnsaved } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { Danger, Unread, useAllergyName, Who } from './AllergyLine'
import { allergiesOf, prescriptionsOf, put, reload, useShared, type Allergy, type Known } from './shared'
import './text'

const addButton = 'allergy-add'

/** What the patient must not get, and whether anybody asked. The three answers must never look alike. */
export default function Allergies({ patientId }: { patientId: string }) {
  const { t } = useText()
  const nameOf = useAllergyName()
  const address = allergiesOf(patientId)
  const { value: known, error } = useShared<Known>(address)
  const [open, setOpen] = useState<Allergy | 'new'>()
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState<unknown>()
  // The same id until it works, so that trying again never saves it twice.
  const noneId = useRef(crypto.randomUUID())

  function saved(now: Known) {
    put(address, now)
    void reload(prescriptionsOf(patientId)) // one of them may fit now
  }
  async function none(id: string, body: object) {
    setBusy(true)
    setFailed(undefined)
    try {
      saved(await call<Known>('PUT', `${address}/none/${id}`, body))
      noneId.current = crypto.randomUUID()
      document.getElementById(addButton)?.focus()
    } catch (e) {
      setFailed(e)
      if (e instanceof Problem && e.code === 'changed_by_someone_else') void reload(address)
    } finally {
      setBusy(false)
    }
  }
  function close() {
    setOpen(undefined)
    setTimeout(() => document.getElementById(addButton)?.focus())
  }

  const asked = known?.asked
  const has = !!known?.allergies.some((a) => a.state !== 'over')
  return (
    <Panel title={t('medicines.allergies')} actions={known?.maySave && !open && (
      <>
        <Button id={addButton} kind="other" onClick={() => setOpen('new')}>{t('medicines.addAllergy')}</Button>
        {!has && <Button kind="other" busy={busy} onClick={() => none(noneId.current, {})}>{t(asked ? 'medicines.askedAgain' : 'medicines.sayNone')}</Button>}
      </>
    )}>
      {error !== undefined ? <Unread error={error} patientId={patientId} /> : !known && <p>{t('loading')}</p>}
      {known?.state === 'not_asked' && <p><Status kind="warn">{t('medicines.notAsked')}</Status></p>}
      {asked && (
        <div className="visit-line">
          <p>{t('medicines.none')} <span className="hint">{t('medicines.asked')} <Who at={asked.recorded} by={asked.by} /></span></p>
          {known?.maySave && <Button kind="other" busy={busy} onClick={() => none(asked.id, { mistake: true, version: asked.version })}>{t('medicines.wasMistake')}</Button>}
        </div>
      )}
      {known?.state === 'recorded' && !has && <p>{t('medicines.onlyOver')}</p>}
      {!!known?.allergies.length && (
        <table role="table" className="table field-table" aria-label={t('medicines.allergies')}>
          <thead role="rowgroup"><tr role="row">{['to', 'reaction', 'recorded', ...(known.maySave ? ['change'] : [])].map((h) => <th key={h} role="columnheader" scope="col">{t(`medicines.${h}`)}</th>)}</tr></thead>
          <tbody role="rowgroup">
            {known.allergies.map((a) => (
              <tr key={a.id} role="row">
                <th role="rowheader" scope="row"><bdi className="visit-name">{nameOf(a)}</bdi>{a.state === 'over' ? <> <Status>{t('medicines.over')}</Status></> : <Danger of={a} />}</th>
                <td role="cell" data-heading={t('medicines.reaction')}>{a.reaction ? <bdi>{a.reaction}</bdi> : <span className="hint">{t('medicines.howNone')}</span>}</td>
                <td role="cell" className="hint"><span><Who at={a.recorded} by={a.by} /></span></td>
                {known.maySave && <td role="cell"><Button kind="other" aria-label={t('medicines.changeOne', { name: nameOf(a) })} onClick={() => setOpen(a)}>{t('medicines.change')}</Button></td>}
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {failed !== undefined && <ProblemNotice error={failed} />}
      {open && <AllergyForm key={open === 'new' ? '' : open.id} start={open === 'new' ? undefined : open} address={address} newest={(id) => known?.allergies.find((a) => a.id === id)}
        onSaved={(now) => { saved(now); close() }} onClose={close} />}
    </Panel>
  )
}

type Typed = { to: string; reaction: string; severity: NonNullable<Allergy['severity']> | ''; certain: 'yes' | 'no' | ''; state: 'active' | 'over' | 'mistake' }
const typedFrom = (a?: Allergy): Typed => ({ to: a?.to ?? '', reaction: a?.reaction ?? '', severity: a?.severity ?? '', certain: a?.certain === undefined ? '' : a.certain ? 'yes' : 'no', state: a?.state ?? 'active' })

function AllergyForm({ start, address, newest, onSaved, onClose }: { start?: Allergy; address: string; newest: (id: string) => Allergy | undefined; onSaved: (known: Known) => void; onClose: () => void }) {
  const { t } = useText()
  const [id] = useState(() => start?.id ?? crypto.randomUUID())
  const [before, setBefore] = useState(start)
  const [typed, setTyped] = useState(() => typedFrom(start))
  const [asked, setAsked] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const box = useRef<HTMLFormElement>(null)
  const mistake = useMistakes(error)
  const set = (change: Partial<Typed>) => busy || setTyped({ ...typed, ...change })
  const first = typedFrom(start)
  useUnsaved((Object.keys(typed) as (keyof Typed)[]).some((k) => typed[k] !== first[k]) && t('medicines.leave'))
  useEffect(() => box.current?.querySelector('input')?.focus(), [])

  // After somebody else changed it, the table above shows theirs, and saving again is a decision.
  const now = newest(id)
  const theirs = error instanceof Problem && error.code === 'changed_by_someone_else' && now && now.version !== before?.version
  useEffect(() => { if (theirs) setBefore(now) }, [theirs])

  const unnamed = !!start && !start.to
  const needed = (missing: boolean, key: string) => (asked && missing ? t(key) : undefined)
  const noName = !typed.to.trim() && !unnamed && typed.state !== 'mistake'
  async function save() {
    setAsked(true)
    setError(undefined)
    if (noName || (!start && !(typed.severity && typed.certain))) return void setTimeout(() => box.current?.querySelector<HTMLElement>('[aria-invalid] input, input[aria-invalid]')?.focus())
    setBusy(true)
    try {
      onSaved(await call<Known>('PUT', `${address}/${id}`, {
        version: before?.version, to: typed.to, reaction: typed.reaction, severity: typed.severity || undefined, certain: typed.certain ? typed.certain === 'yes' : undefined, state: typed.state,
      }))
    } catch (e) {
      setError(e)
      setBusy(false)
      if (e instanceof Problem && e.code === 'changed_by_someone_else') void reload(address)
    }
  }
  return (
    <form ref={box} className="form" noValidate aria-label={t(start ? 'medicines.changeAllergy' : 'medicines.addAllergy')} onSubmit={(e) => { e.preventDefault(); if (!busy) void save() }}>
      <Field label={t('medicines.to')} hint={t('medicines.toHint')} aria-required maxLength={200} autoComplete="off" readOnly={busy} value={typed.to} error={needed(noName, 'medicines.toNeeded') ?? mistake('to')} onChange={(e) => set({ to: e.target.value })} />
      <Field label={t('medicines.reaction')} hint={t('medicines.reactionHint')} maxLength={500} autoComplete="off" readOnly={busy} value={typed.reaction} error={mistake('reaction')} onChange={(e) => set({ reaction: e.target.value })} />
      <Choice label={t('medicines.severity')} required value={typed.severity} readOnly={busy} error={needed(!start && !typed.severity, 'medicines.choose')} onChange={(severity) => set({ severity })}
        options={(['high', 'low', 'unknown'] as const).map((value) => ({ value, label: t(`medicines.severity.${value}`) }))} />
      <Choice label={t('medicines.certain')} required value={typed.certain} readOnly={busy} error={needed(!start && !typed.certain, 'medicines.choose')} onChange={(certain) => set({ certain })}
        options={(['yes', 'no'] as const).map((value) => ({ value, label: t(`medicines.certain.${value}`) }))} />
      {start && <div className="wide"><Choice label={t('medicines.now')} hint={t('medicines.nowHint')} value={typed.state} readOnly={busy} onChange={(state) => set({ state })}
        options={(['active', 'over', 'mistake'] as const).map((value) => ({ value, label: t(`medicines.now.${value}`) }))} /></div>}
      {error !== undefined && <ProblemNotice error={error} />}
      <div className="actions">
        <Button type="submit" busy={busy}>{t('medicines.save')}</Button>
        <Button kind="other" disabled={busy} onClick={onClose}>{t('medicines.cancel')}</Button>
      </div>
    </form>
  )
}
