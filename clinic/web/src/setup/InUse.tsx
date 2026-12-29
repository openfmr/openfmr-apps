import { Problem, ProblemNotice, useText } from '@openfmr/kit'
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { loadSetups, type InUse, type Saved } from './setups'

const Current = createContext<{ setups: InUse; reload: () => Promise<void>; old: (name: string) => boolean; coming: () => boolean } | undefined>(undefined)

const minute = 60_000

/**
 * Loads what the clinic set up before any screen opens, and looks for changes now and then when
 * another screen opens. A screen keeps the setup that it opened with, so that no form changes
 * under someone's hands.
 */
export function Setups({ path, children }: { path: string; children: ReactNode }) {
  const { t } = useText()
  const [setups, setSetups] = useState<InUse>()
  const [error, setError] = useState<unknown>()
  const loaded = useRef(0)
  const read = useRef<Record<string, number>>({}) // when each one was last read
  const [busy, setBusy] = useState(false)
  const old = useCallback((name: string) => Date.now() - (read.current[name] ?? 0) > minute, [])
  const reload = useCallback(async () => {
    loaded.current = Date.now()
    setBusy(true)
    try {
      const now = await loadSetups()
      for (const [name, one] of Object.entries(now)) if (one?.problem !== 'unreachable') read.current[name] = Date.now()
      // If one can't be read just now, the last one that was read is better than none.
      setSetups((before) => Object.fromEntries(Object.entries(now).map(([name, one]) => [name, one?.problem === 'unreachable' && before?.[name] ? before[name] : one])))
      setError(undefined)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }, [])
  useEffect(() => {
    if (Date.now() - loaded.current > minute) void reload()
  }, [path, reload])

  if (!setups) return <div className="content">{error === undefined ? <p role="status">{t('loading')}</p> : <ProblemNotice error={error} retry={reload} />}</div>
  // Everybody sees the clinic's look, also who may not read its setup.
  const problems = Object.entries(setups).filter(([name, one]) => one?.problem && one.problem !== 'unreachable' && !(name === 'theme' && one.problem === 'not_allowed'))
  return (
    <Current value={{ setups, reload, old, coming: () => busy || Date.now() - loaded.current > minute }}>
      {problems.length > 0 && (
        <div className="content"><div className="notice" role="status">{problems.map(([name, one]) => <p key={name}>{t(`setup.problem.${one!.problem}`, { what: t(`setup.name.${name}`) })}</p>)}</div></div>
      )}
      {children}
    </Current>
  )
}

export function useSetups() {
  const current = useContext(Current)
  if (!current) throw new Error('outside Setups')
  return current
}

/**
 * One setup, as it was when the screen opened. Without a `setup` the usual one counts, but if
 * nobody knows what the clinic requires, `unreachable` holds what to show instead of the screen.
 * With `now`, a screen that opens after a pause waits until the setup was read again.
 */
export function useSetup<S>({ name }: { name: string }, { now = false } = {}): { setup?: S; version: string; unreachable?: ReactNode; renew: () => Promise<void> } {
  const { t } = useText()
  const { setups, reload, old, coming } = useSetups()
  const [opened, setOpened] = useState<Saved<S>>()
  const kept = useRef(opened)
  const unread = setups[name]?.problem === 'unreachable'
  if (!kept.current && !unread && !(now && old(name))) kept.current = (setups[name] ?? {}) as Saved<S>
  const newest = useRef(setups)
  newest.current = setups
  /** Takes over what the clinic changed meanwhile. */
  const renew = useCallback(async () => {
    await reload()
    await new Promise((done) => setTimeout(done)) // until it is on the screen
    kept.current = (newest.current[name] ?? {}) as Saved<S>
    setOpened(kept.current)
  }, [reload, name])
  if (kept.current) return { setup: kept.current.setup, version: kept.current.version ?? '', renew }
  return { version: '', renew, unreachable: <div className="content">{coming() ? <p role="status">{t('loading')}</p> : <ProblemNotice error={new Problem('engine_unreachable')} retry={reload} />}</div> }
}
