import { Problem, ProblemNotice, useText } from '@openfmr/kit'
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { loadSetups, type InUse, type Saved } from './setups'

const Current = createContext<{ setups: InUse; reload: () => Promise<void> } | undefined>(undefined)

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
  const reload = useCallback(async () => {
    loaded.current = Date.now()
    try {
      const now = await loadSetups()
      // If one can't be read just now, the last one that was read is better than none.
      setSetups((before) => Object.fromEntries(Object.entries(now).map(([name, one]) => [name, one?.problem === 'unreachable' && before?.[name] ? before[name] : one])))
      setError(undefined)
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => {
    if (Date.now() - loaded.current > minute) void reload()
  }, [path, reload])

  if (!setups) return <div className="content">{error === undefined ? <p role="status">{t('loading')}</p> : <ProblemNotice error={error} retry={reload} />}</div>
  // Everybody sees the clinic's look, also who may not read its setup.
  const problems = Object.entries(setups).filter(([name, one]) => one?.problem && one.problem !== 'unreachable' && !(name === 'theme' && one.problem === 'not_allowed'))
  return (
    <Current value={{ setups, reload }}>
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
 */
export function useSetup<S>({ name }: { name: string }): { setup?: S; unreachable?: ReactNode } {
  const { setups, reload } = useSetups()
  const [opened, setOpened] = useState(setups[name])
  const waits = opened?.problem === 'unreachable'
  useEffect(() => {
    if (waits && setups[name]?.problem !== 'unreachable') setOpened(setups[name])
  }, [waits, setups, name])
  if (waits) return { unreachable: <div className="content"><ProblemNotice error={new Problem('engine_unreachable')} retry={reload} /></div> }
  return { setup: (opened as Saved<S> | undefined)?.setup }
}
