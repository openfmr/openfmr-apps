import { Button, go, Link, Panel, ProblemNotice, useMistakes, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { detailsOf, duplicates, isProblem, type Line, merge, mistakesIn, read, same, store, tidy } from './details'
import { forget, keep, type Draft, useLeaveWarning } from './draft'
import { shown, type FieldSetup } from './fields'
import { OneField } from './OneField'
import { People } from './People'
import { Value } from './Value'

// After a lost answer, the patient that this form registered could look like its own double.
const find = async (fields: FieldSetup[], d: Draft, signal: AbortSignal) => (await duplicates(tidy(fields, d.typed), signal)).filter((p) => p.id !== d.id)

/** The same before saving, but a slow or failing search must not stop anybody from saving. */
async function findQuickly(fields: FieldSetup[], d: Draft) {
  try {
    return await find(fields, d, AbortSignal.timeout(4000))
  } catch (e) {
    if (isProblem(e, 'login_needed')) throw e
    return []
  }
}

// After these nobody knows whether it was saved.
const unsure = ['offline', 'engine_unreachable', 'internal']

/** Registers a patient, or changes one if the draft has a version. `place` is where it can go on after a new login. */
export function PatientForm({ setup, place, start, resumed }: { setup: FieldSetup[]; place: string; start: Draft; resumed: boolean }) {
  const { t } = useText()
  const fields = shown(setup)
  const [draft, setDraft] = useState(start)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [mistakes, setMistakes] = useState<ReturnType<typeof mistakesIn>>({})
  const [alike, setAlike] = useState<Line[]>([])
  const [conflict, setConflict] = useState<string[]>()
  const form = useRef<HTMLFormElement>(null)
  const alikeBox = useRef<HTMLDivElement>(null)
  const conflictBox = useRef<HTMLDivElement>(null)
  const saving = useRef(false)
  const open = useRef(true)
  const alikeNow = useRef<Line[]>([])
  const alikeSince = useRef(0) // when somebody new appeared among them
  const [focus, setFocus] = useState<{ on: 'mistake' | 'alike' | 'conflict' }>()

  const latest = useRef(draft)
  latest.current = draft

  const { id, version, before, typed } = draft
  const isNew = version === undefined
  const fromServer = useMistakes(error)
  useLeaveWarning(!same(tidy(fields, typed), before), t('patients.leave'))

  useEffect(() => {
    forget()
    open.current = true
    return () => void (open.current = false)
  }, [])

  useEffect(() => {
    if (focus?.on === 'mistake') form.current?.querySelector<HTMLElement>('[aria-invalid]')?.focus()
    if (focus?.on === 'alike') alikeBox.current?.focus()
    if (focus?.on === 'conflict') conflictBox.current?.focus()
  }, [focus])

  function set(name: string, value: string) {
    if (saving.current) return // it would be lost when the answer comes
    setDraft((d) => ({ ...d, typed: { ...d.typed, [name]: value } }))
    setMistakes((m) => ({ ...m, [name]: undefined }))
  }

  function showAlike(found: Line[]) {
    if (found.some((f) => !alikeNow.current.some((a) => a.id === f.id))) alikeSince.current = Date.now()
    alikeNow.current = found
    setAlike(found)
  }

  // Looks for the same person while typing, whenever it pauses. If that fails, saving asks again.
  const { givenName, familyName, birthDate, phone } = tidy(fields, typed)
  useEffect(() => {
    if (!isNew) return
    const stop = new AbortController()
    const timer = setTimeout(async () => {
      if (!givenName && !familyName && !phone) return showAlike([])
      try {
        showAlike(await find(fields, latest.current, stop.signal))
      } catch (e) {
        if (!stop.signal.aborted && isProblem(e, 'login_needed')) keep(place, latest.current)
      }
    }, 400)
    return () => {
      clearTimeout(timer)
      stop.abort()
    }
  }, [isNew, givenName, familyName, birthDate, phone])

  async function save() {
    if (saving.current) return
    // The second half of a double click must not answer a question that has only just appeared.
    if (alike.length && Date.now() - alikeSince.current < 700) return
    const details = tidy(fields, typed)
    const wrong = mistakesIn(fields, details, before, isNew)
    setError(undefined)
    setMistakes(wrong)
    if (Object.values(wrong).some(Boolean)) return setFocus({ on: 'mistake' })

    saving.current = true
    setBusy(true)
    let now: Draft = { ...draft, typed: details }
    try {
      if (isNew && !draft.sent.length) {
        const found = await findQuickly(fields, now)
        if (found.some((f) => !alikeNow.current.some((a) => a.id === f.id))) {
          showAlike(found)
          return setFocus({ on: 'alike' })
        }
      }
      if (isNew) now = { ...now, sent: [...now.sent, details] }
      setDraft(now)
      try {
        await store(id, version, details)
      } catch (e) {
        if (!isProblem(e, 'changed_by_someone_else')) throw e
        const saved = await read(id)
        const theirs = detailsOf(fields, saved)
        // While registering, an earlier try of this very form may have been saved.
        const mine = isNew && now.sent.some((s) => same(s, theirs))
        const last = isNew ? (now.sent.at(-2) ?? details) : before
        now = { ...now, version: saved.version, before: theirs, typed: mine ? details : merge(details, last, theirs) }
        if (!mine) {
          setDraft(now)
          setConflict(fields.map((f) => f.id).filter((n) => theirs[n] !== last[n] || now.typed[n] !== theirs[n]))
          return setFocus({ on: 'conflict' })
        }
        await store(id, saved.version, details)
      }
      if (open.current) go(`/patients/${id}`)
    } catch (e) {
      if (isProblem(e, 'login_needed')) keep(place, now)
      setError(e)
      setFocus({ on: 'mistake' })
    } finally {
      saving.current = false
      setBusy(false)
    }
  }

  const explain = (name: string) => {
    const key = mistakes[name]
    return key ? t(key) : fromServer(name)
  }

  return (
    <>
      {resumed && <p role="status">{t('patients.resumed')}</p>}
      {conflict && (
        <div ref={conflictBox} tabIndex={-1} role="alert">
          <Panel title={t('patients.differences')}>
            <p>{t('patients.conflict')}</p>
            {conflict.length === 0 && <p>{t('patients.conflictElsewhere')}</p>}
          {conflict.length > 0 && (
            <table className="table">
              <thead><tr><th scope="col">{t('patients.detail')}</th><th scope="col">{t('patients.savedNow')}</th><th scope="col">{t('patients.typed')}</th></tr></thead>
              <tbody>
                {fields.filter((f) => conflict.includes(f.id)).map((f) => {
                  const mine = tidy(fields, typed)[f.id]!
                  const theirs = before[f.id]!
                  return (
                    <tr key={f.id}>
                      <th scope="row">{t(f.label)}</th>
                      <td><Value field={f} value={theirs} /></td>
                      <td>
                        {mine === theirs ? t('patients.sameNow') : (
                          <><Value field={f} value={mine} /><Button kind="other" onClick={() => set(f.id, theirs)}>{t('patients.useSaved')}<span className="hidden"> ({t(f.label)})</span></Button></>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          )}
          </Panel>
        </div>
      )}
      <Panel title={t('patients.details')}>
      <form ref={form} className="form" noValidate autoComplete="off" onSubmit={(e) => { e.preventDefault(); void save() }}>
        {fields.map((f) => <OneField key={f.id} field={f} value={typed[f.id]!} error={explain(f.id)} onChange={(v) => set(f.id, v)} />)}
        <div ref={alikeBox} className="wide" tabIndex={-1} role="status">
          {isNew && alike.length > 0 && (
            <>
              <p>{t('patients.alike')}</p>
              <People people={alike} label={t('patients.alikeList')} newTab />
            </>
          )}
        </div>
        {error !== undefined && <ProblemNotice error={error} />}
        {isNew && unsure.some((code) => isProblem(error, code)) && <p className="wide">{t('patients.saveAgain')}</p>}
        <div className="actions">
          <Button type="submit" busy={busy}>{t(alike.length && isNew ? 'patients.saveNew' : 'patients.save')}</Button>
          <Link className="button other" href={isNew ? '/' : `/patients/${id}`}>{t('patients.cancel')}</Link>
        </div>
      </form>
      </Panel>
    </>
  )
}
