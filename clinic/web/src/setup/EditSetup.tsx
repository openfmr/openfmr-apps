import { Button, call, formatDateTime, Page, Panel, Problem, ProblemNotice, Status, toTop, useText, useUnsaved } from '@openfmr/kit'
import { useCallback, useContext, useEffect, useRef, useState } from 'react'
import { MyRole } from '../roles'
import './appointmentsText'
import { useSetups } from './InUse'
import { FromElsewhere } from './FromElsewhere'
import { draftWaits, sameSetup as same, type Both, type Kind, type Saved } from './setups'

type Older<S> = { versions: Saved<S>[]; cursor: string }

/** Where an administrator changes a setup: as a draft first, which nobody works with until it is switched on. */
export default function EditSetup<S>({ kind }: { kind: Kind<S> }) {
  const address = `/api/setup/${kind.name}`
  const { t, language } = useText()
  const { reload } = useSetups()
  const [both, setBoth] = useState<Both<S>>()
  const [mine, setMine] = useState<S>()
  const [older, setOlder] = useState<Older<S>>()
  const [error, setError] = useState<unknown>()
  const [conflict, setConflict] = useState<{ theirs: S; looking: boolean; also: boolean }>()
  const myDraft = useRef('') // the version that this screen saved last
  const conflictBox = useRef<HTMLDivElement>(null)
  const state = useRef<HTMLParagraphElement>(null)
  const [busy, setBusy] = useState(false)
  const [asking, setAsking] = useState(false)
  const [done, setDone] = useState('')
  const [switched, setSwitched] = useState<{ before: S; after: S }>()
  const role = useContext(MyRole)

  const inUse = both?.current.setup ?? kind.usual
  const kept = both?.draft.setup ?? inUse // what this screen would show if it was opened now
  const shown = conflict?.looking ? conflict.theirs : mine ?? kept
  const edited = mine !== undefined && !same(mine, kept)
  const isDraft = !!both?.current.problem || !same(shown, inUse) // over a damaged one, the usual one can be switched on too
  const waiting = edited || !!both?.draft.setup && isDraft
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
  const asked = !!conflict
  useEffect(() => {
    if (asked) conflictBox.current?.focus()
  }, [asked])

  /** Does one thing. If a colleague was faster, it shows both and lets the person choose. */
  async function attempt(work: () => Promise<string>) {
    setBusy(true)
    setError(undefined)
    setDone('')
    setSwitched(undefined)
    try {
      setDone(await work()) // the key of a text
    } catch (e) {
      if (e instanceof Problem && e.code === 'changed_by_someone_else') await ask().catch(setError)
      else {
        setError(e)
        toTop()
      }
    } finally {
      setAsking(false)
      setBusy(false)
    }
  }
  async function ask() {
    setMine((m) => m ?? shown)
    const [now] = await Promise.all([read(), reload()]) // the app works with theirs from now on
    // Theirs is their draft if there is a new one, or else what they switched on. The draft can
    // also be the one that this screen has just saved.
    const drafted = now.draft.version !== both?.draft.version && now.draft.version !== myDraft.current ? now.draft.setup : undefined
    const switched = now.current.version !== both?.current.version
    setConflict({ theirs: drafted ?? now.current.setup ?? kind.usual, looking: false, also: !!drafted && switched })
  }
  const saveDraft = async (setup: S | null) => {
    const before = mine
    const draft = await call<Saved<S>>('PUT', `${address}/draft`, { setup, version: both?.draft.version ?? '' })
    setBoth((b) => b && { ...b, draft })
    myDraft.current = draft.version ?? ''
    setMine((m) => (m === before || same(m, setup) ? undefined : m)) // it may have been changed since
    return draft
  }
  const keep = () => attempt(async () => {
    await saveDraft(shown)
    return 'setup.draftSaved'
  })
  const discard = () => attempt(async () => {
    await saveDraft(null)
    return 'setup.discarded'
  })
  const switchOn = () => attempt(async () => {
    const draft = edited || !both?.draft.setup ? await saveDraft(shown) : both.draft
    await call('POST', `${address}/use`, { draft: draft.version, current: both?.current.version ?? '' })
    await Promise.all([read(), reload()])
    setSwitched({ before: inUse, after: shown })
    toTop()
    return 'setup.switchedOn'
  })
  /** Ends the question. Whatever was not chosen is dropped, so the buttons say so. */
  function choose(theirs: boolean) {
    setConflict(undefined)
    if (theirs) {
      setMine(same(conflict!.theirs, kept) ? undefined : conflict!.theirs)
      // A draft that this screen saved is mine as well, so it goes too.
      if (both?.draft.setup && both.draft.version === myDraft.current) void discard()
    }
    state.current?.focus()
  }
  /** Buttons that go away when pressed leave the focus here. */
  const leave = (work: () => void) => () => {
    work()
    state.current?.focus()
  }
  const change = (setup: S) => {
    setMine(setup)
    setDone('')
    setAsking(false)
  }

  const openOlder = (version: string) => attempt(async () => {
    const { setup } = await call<Saved<S>>('POST', `${address}/versions/${version}`, {})
    if (setup) change(setup)
    return ''
  })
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
      <Button kind="other" autoFocus aria-describedby="setup-sure" onClick={leave(() => setAsking(false))}>{t('setup.goBack')}</Button>
    </>
  ) : (
    <>
      {waiting && <p id="setup-waits" className="hint">{t('setup.notYet')}</p>}
      {isDraft && <Button busy={busy} aria-describedby={waiting ? 'setup-waits' : undefined} onClick={() => setAsking(true)}>{t('setup.switchOn')}</Button>}
      {edited && <Button kind="other" busy={busy} onClick={keep}>{t('setup.saveDraft')}</Button>}
      {waiting && <Button kind="other" busy={busy} onClick={edited ? leave(() => setMine(undefined)) : discard}>{t(edited ? 'setup.undo' : 'setup.discard')}</Button>}
    </>
  ))
  return (
    <Page title={t(kind.title)} tab={t(kind.title)} actions={actions} staying>
      {error !== undefined && <ProblemNotice error={error} retry={both ? undefined : open} />}
      {conflict && (
        <div className="notice" role="alert" ref={conflictBox} tabIndex={-1}>
          <p>{t('setup.conflict')} {t(conflict.looking ? 'setup.showsTheirs' : 'setup.showsMine')} {conflict.also && t('setup.alsoSwitched')}</p>
          <div className="actions">
            <Button kind="other" onClick={() => setConflict({ ...conflict, looking: !conflict.looking })}>{t(conflict.looking ? 'setup.lookAtMine' : 'setup.lookAtTheirs')}</Button>
            <Button kind="other" onClick={() => choose(true)}>{t('setup.useTheirs')}</Button>
            <Button kind="other" onClick={() => choose(false)}>{t('setup.keepMine')}</Button>
          </div>
        </div>
      )}
      {!both && error === undefined && <p role="status">{t('loading')}</p>}
      {both && (
        <>
          <p role="status" ref={state} tabIndex={-1}>
            <Status kind={isDraft ? 'warn' : 'ok'}>{t(edited ? 'setup.state.edited' : isDraft ? 'setup.state.draft' : 'setup.state.inUse')}</Status> {done && t(done)} {done && switched && kind.effect?.(switched.before, switched.after, t, role)}
          </p>
          <fieldset className="plain" disabled={!!conflict}>
            <kind.Editor setup={shown} onChange={change} />
            <Panel title={t('setup.start')}>
              <p className="hint">{t('setup.startHint')}</p>
              <div className="actions">
                {kind.starts.map((s) => <Button key={s.label} kind="other" onClick={() => change(s.setup)}>{t(s.label)}</Button>)}
              </div>
            </Panel>
            {kind.shared && <FromElsewhere kind={kind} shown={shown} edited={edited} draft={draftWaits(kind, both)} onChange={change} onInstalled={async () => void (await Promise.all([read(), reload()]))} />}
            {older && older.versions.length > 0 && (
              <Panel title={t('setup.versions')}>
                <table role="table" className="table field-table">
                  <thead role="rowgroup"><tr role="row"><th role="columnheader" scope="col">{t('setup.since')}</th><th role="columnheader" scope="col">{t('setup.content')}</th><th role="columnheader" scope="col"><span className="hidden">{t('setup.open')}</span></th></tr></thead>
                  <tbody role="rowgroup">
                    {older.versions.map((v) => {
                      const when = v.saved ? formatDateTime(v.saved, language) : ''
                      return (
                        <tr key={v.version} role="row">
                          <th role="rowheader" scope="row">{when}</th>
                          <td role="cell">{v.setup ? kind.summary(v.setup, t) : t('setup.unreadable')}</td>
                          <td role="cell">{v.version === both.current.version ? t('setup.state.inUse') : v.setup && <Button kind="other" aria-label={t('setup.openVersion', { when })} busy={busy} onClick={() => openOlder(v.version!)}>{t('setup.open')}</Button>}</td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
                {older.cursor && <Button kind="other" onClick={showOlder}>{t('setup.showOlder')}</Button>}
              </Panel>
            )}
          </fieldset>
        </>
      )}
    </Page>
  )
}
