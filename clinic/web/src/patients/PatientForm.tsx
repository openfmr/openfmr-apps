import { Button, go, Link, Panel, ProblemNotice, useMistakes, useText, useUnsaved } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { duplicates, isProblem, type Line, mistakesIn, same, store, tidy } from './details'
import { type Draft, settle } from './draft'
import { nameFields, shown, type FieldSetup } from './fields'
import { OneField } from './OneField'
import { People } from './People'
import { Value } from './Value'

// After a lost answer, the patient that this form registered could look like its own double.
const find = async (fields: FieldSetup[], d: Draft, signal: AbortSignal) => (await duplicates(tidy(fields, d.typed), signal)).filter((p) => p.id !== d.id)

// After these nobody knows whether it was saved.
const unsure = ['offline', 'engine_unreachable', 'internal']

/** Registers a patient, or changes one if the draft has a version. */
export function PatientForm({ setup, start }: { setup: FieldSetup[]; start: Draft }) {
  const { t } = useText()
  const fields = shown(setup)
  const nameIds = fields.map((f) => f.id).filter((id) => nameFields.includes(id))
  const [draft, setDraft] = useState(start)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [mistakes, setMistakes] = useState<ReturnType<typeof mistakesIn>>({})
  const [alike, setAlike] = useState<Line[]>([])
  const [alikeFailed, setAlikeFailed] = useState(false)
  const [conflict, setConflict] = useState<string[]>()
  const form = useRef<HTMLFormElement>(null)
  const alikeBox = useRef<HTMLDivElement>(null)
  const conflictBox = useRef<HTMLDivElement>(null)
  const saving = useRef(false)
  const open = useRef(true)
  const alikeNow = useRef<Line[]>([])
  const alikeSince = useRef(0) // when somebody new appeared among them
  const [focus, setFocus] = useState<{ on: 'mistake' | 'alike' | 'conflict' | 'next' }>()

  const latest = useRef(draft)
  latest.current = draft

  const { id, version, before, typed } = draft
  const isNew = version === undefined
  const fromServer = useMistakes(error)
  useUnsaved((draft.sent.length > 0 || !same(tidy(setup, typed), before)) && t('patients.leave'))

  useEffect(() => {
    open.current = true
    return () => void (open.current = false)
  }, [])

  useEffect(() => {
    if (focus?.on === 'mistake') form.current?.querySelector<HTMLElement>('input[aria-invalid], select[aria-invalid], textarea[aria-invalid], [role=radiogroup][aria-invalid] input')?.focus()
    if (focus?.on === 'alike') alikeBox.current?.focus()
    if (focus?.on === 'conflict') conflictBox.current?.focus()
    if (focus?.on === 'next') (conflictBox.current?.querySelector('button') ?? form.current?.querySelector<HTMLElement>('[type=submit]'))?.focus()
  }, [focus])

  function set(name: string, value: string) {
    if (saving.current) return // the fields say so too
    setDraft((d) => ({ ...d, typed: { ...d.typed, [name]: value } }))
    setMistakes((m) => ({ ...m, [name]: undefined }))
  }

  function showAlike(found: Line[]) {
    if (found.some((f) => !alikeNow.current.some((a) => a.id === f.id))) alikeSince.current = Date.now()
    alikeNow.current = found
    setAlike(found)
    setAlikeFailed(false)
  }

  // Looks for the same person while typing, whenever it pauses. If that fails, saving asks again.
  const { givenName, familyName, birthDate, phone } = tidy(setup, typed)
  useEffect(() => {
    if (!isNew) return
    const stop = new AbortController()
    const timer = setTimeout(async () => {
      if (!givenName && !familyName && !phone) return showAlike([])
      await find(fields, latest.current, stop.signal).then(showAlike, () => stop.signal.aborted || setAlikeFailed(true))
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
    const details = tidy(setup, typed)
    const wrong = mistakesIn(fields, details, before, isNew)
    setError(undefined)
    setMistakes(wrong)
    if (Object.values(wrong).some(Boolean)) return setFocus({ on: 'mistake' })

    saving.current = true
    setBusy(true)
    let now: Draft = { ...draft, typed: details }
    const know = (next: Draft) => {
      now = next
      setDraft(next)
    }
    try {
      if (isNew && !now.sent.length) {
        // A slow or failing search must not stop anybody from saving.
        const found = await find(fields, now, AbortSignal.timeout(4000)).catch((e) => {
          if (isProblem(e, 'login_needed')) throw e
          setAlikeFailed(true)
          return []
        })
        if (found.some((f) => !alikeNow.current.some((a) => a.id === f.id))) {
          showAlike(found)
          return setFocus({ on: 'alike' })
        }
      }
      let unknown = now.sent.length > 0
      for (let tries = 1; ; tries++) {
        if (unknown) {
          const { draft: next, foreign } = await settle(now, setup, fields)
          know(next)
          if (foreign) {
            setConflict(fields.map((f) => f.id).filter((n) => next.before[n] !== foreign[n] || next.typed[n] !== next.before[n]))
            return setFocus({ on: 'conflict' })
          }
        }
        if (now.version !== undefined && same(now.typed, now.before)) break
        know({ ...now, sent: [...now.sent, { version: now.version, before: now.before, typed: now.typed }] })
        try {
          await store(id, now, fields)
          break
        } catch (e) {
          unknown = isProblem(e, 'changed_by_someone_else')
          if (!unknown && !unsure.some((code) => isProblem(e, code))) know({ ...now, sent: now.sent.slice(0, -1) })
          if (!unknown || tries === 3) throw e
        }
      }
      if (open.current) go(`/patients/${id}`, { ask: false })
    } catch (e) {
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
                  const mine = tidy(setup, typed)[f.id]!
                  const theirs = before[f.id]!
                  return (
                    <tr key={f.id}>
                      <th scope="row">{t(f.label)}</th>
                      <td><Value field={f} value={theirs} /></td>
                      <td>
                        {mine === theirs ? t('patients.sameNow') : (
                          <><Value field={f} value={mine} /><Button kind="other" onClick={() => { set(f.id, theirs); setFocus({ on: 'next' }) }}>{t('patients.useSaved')}<span className="hidden"> ({t(f.label)})</span></Button></>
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
        {nameIds.length > 1 && <p className="hint wide">{t('patients.nameHint')}</p>}
        {fields.map((f) => <OneField key={f.id} field={nameIds.length === 1 && f.id === nameIds[0] ? { ...f, required: true } : f} readOnly={busy} value={typed[f.id]!} error={explain(f.id)} onChange={(v) => set(f.id, v)} />)}
        <div ref={alikeBox} className="wide" tabIndex={-1} role="status">
          {isNew && alikeFailed && <p>{t('patients.alikeFailed')}</p>}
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
          <span role="status" className="hint">{busy && t('patients.saving')}</span>
        </div>
      </form>
      </Panel>
    </>
  )
}
