import { Button, call, formatDateTime, Page, Panel, Problem, ProblemNotice, Status, useText, useUnsaved } from '@openfmr/kit'
import { useCallback, useEffect, useState } from 'react'
import { useSetups } from './InUse'
import type { Kind, Saved } from './setups'

type Both<S> = { current: Saved<S>; draft: Saved<S> }
type Older<S> = { versions: Saved<S>[]; cursor: string }

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b)

/** Where an administrator changes a setup: as a draft first, which nobody works with until it is switched on. */
export function EditSetup<S>({ kind }: { kind: Kind<S> }) {
  const address = `/api/setup/${kind.name}`
  const { t, language } = useText()
  const { reload } = useSetups()
  const [both, setBoth] = useState<Both<S>>()
  const [mine, setMine] = useState<S>()
  const [older, setOlder] = useState<Older<S>>()
  const [error, setError] = useState<unknown>()
  const [conflict, setConflict] = useState(false)
  const [busy, setBusy] = useState(false)
  const [asking, setAsking] = useState(false)
  const [done, setDone] = useState('')

  const inUse = both?.current.setup ?? kind.usual
  const kept = both?.draft.setup ?? inUse // what this screen would show if it was opened now
  const shown = mine ?? kept
  const edited = mine !== undefined && !same(mine, kept)
  const isDraft = !same(shown, inUse)
  useUnsaved(edited && t('setup.leave'))

  const read = useCallback(async () => {
    const [now, past] = await Promise.all([call<Both<S>>('GET', address), call<Older<S>>('POST', `${address}/versions`, {})])
    setBoth(now)
    setOlder(past)
    return now
  }, [address])
  const open = useCallback(async () => {
    setError(undefined)
    try {
      await read()
    } catch (e) {
      setError(e)
    }
  }, [read])
  useEffect(() => void open(), [open])

  /** Does one thing. If a colleague was faster, it shows both and lets the person choose. */
  async function attempt(work: () => Promise<string>) {
    setBusy(true)
    setError(undefined)
    setDone('')
    try {
      setDone(await work())
    } catch (e) {
      if (!(e instanceof Problem && e.code === 'changed_by_someone_else')) setError(e)
      else {
        setMine(shown)
        setConflict(await read().then(() => true, (failed) => { setError(failed); return false }))
      }
    } finally {
      setAsking(false)
      setBusy(false)
    }
  }
  const saveDraft = async (setup: S | null) => {
    const draft = await call<Saved<S>>('PUT', `${address}/draft`, { setup, version: both?.draft.version ?? '' })
    setBoth((b) => b && { ...b, draft })
    setMine(undefined)
    return draft
  }
  const keep = () => attempt(async () => {
    await saveDraft(shown)
    return t('setup.draftSaved')
  })
  const discard = () => attempt(async () => {
    await saveDraft(null)
    return t('setup.discarded')
  })
  const switchOn = () => attempt(async () => {
    const draft = edited || !both?.draft.setup ? await saveDraft(shown) : both.draft
    await call('POST', `${address}/use`, { draft: draft.version, current: both?.current.version ?? '' })
    await Promise.all([read(), reload()])
    return t('setup.switchedOn')
  })
  const change = (setup: S) => {
    setMine(setup)
    setDone('')
    setAsking(false)
  }

  async function showOlder() {
    try {
      const more = await call<Older<S>>('POST', `${address}/versions`, { cursor: older?.cursor })
      setOlder((o) => o && { versions: [...o.versions, ...more.versions], cursor: more.cursor })
    } catch (e) {
      setError(e)
    }
  }

  const actions = both && !conflict && (asking ? (
    <>
      <p id="setup-sure" className="hint">{t('setup.sure')}</p>
      <Button busy={busy} aria-describedby="setup-sure" onClick={switchOn}>{t('setup.switchOnNow')}</Button>
      <Button kind="other" autoFocus aria-describedby="setup-sure" onClick={() => setAsking(false)}>{t('setup.goBack')}</Button>
    </>
  ) : (
    <>
      {isDraft && <Button busy={busy} onClick={() => setAsking(true)}>{t('setup.switchOn')}</Button>}
      {edited && <Button kind="other" busy={busy} onClick={keep}>{t('setup.saveDraft')}</Button>}
      {(edited || both.draft.setup && isDraft) && <Button kind="other" busy={busy} onClick={edited ? () => setMine(undefined) : discard}>{t(edited ? 'setup.undo' : 'setup.discard')}</Button>}
    </>
  ))
  return (
    <Page title={t(kind.title)} tab={t(kind.title)} actions={actions}>
      {error !== undefined && <ProblemNotice error={error} retry={both ? undefined : open} />}
      {conflict && (
        <div className="notice" role="alert">
          <p>{t('setup.conflict')}</p>
          <div className="actions">
            <Button kind="other" onClick={() => { setMine(undefined); setConflict(false) }}>{t('setup.useTheirs')}</Button>
            <Button kind="other" onClick={() => setConflict(false)}>{t('setup.keepMine')}</Button>
          </div>
        </div>
      )}
      {!both && error === undefined && <p role="status">{t('loading')}</p>}
      {both && (
        <>
          <p role="status">
            <Status kind={isDraft ? 'warn' : 'ok'}>{t(edited ? 'setup.state.edited' : isDraft ? 'setup.state.draft' : 'setup.state.inUse')}</Status> {done}
          </p>
          <kind.Editor setup={shown} onChange={change} />
          <Panel title={t('setup.start')}>
            <p className="hint">{t('setup.startHint')}</p>
            <div className="actions">
              {kind.starts.map((s) => <Button key={s.label} kind="other" onClick={() => change(s.setup)}>{t(s.label)}</Button>)}
            </div>
          </Panel>
          {older && older.versions.length > 0 && (
            <Panel title={t('setup.versions')}>
              <table className="table">
                <thead><tr><th scope="col">{t('setup.since')}</th><th scope="col">{t('setup.content')}</th><th scope="col"><span className="hidden">{t('setup.open')}</span></th></tr></thead>
                <tbody>
                  {older.versions.map((v) => {
                    const when = v.saved ? formatDateTime(v.saved, language) : ''
                    return (
                      <tr key={v.version}>
                        <th scope="row">{when}</th>
                        <td>{v.setup ? kind.summary(v.setup, t) : t('setup.unreadable')}</td>
                        <td>{v.version === both.current.version ? t('setup.state.inUse') : v.setup && <Button kind="other" aria-label={t('setup.openVersion', { when })} onClick={() => change(v.setup!)}>{t('setup.open')}</Button>}</td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
              {older.cursor && <Button kind="other" onClick={showOlder}>{t('setup.showOlder')}</Button>}
            </Panel>
          )}
        </>
      )}
    </Page>
  )
}
