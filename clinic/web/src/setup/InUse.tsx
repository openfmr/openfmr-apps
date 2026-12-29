import { Problem, ProblemNotice, useText } from '@openfmr/kit'
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { loadSetups, patientFields, type InUse } from './setups'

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
      setSetups((before) => now['patient-form'].problem === 'unreachable' && before ? { ...now, 'patient-form': before['patient-form'] } : now)
      setError(undefined)
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => {
    if (Date.now() - loaded.current > minute) void reload()
  }, [path, reload])

  if (!setups) return <div className="content">{error === undefined ? <p role="status">{t('loading')}</p> : <ProblemNotice error={error} retry={reload} />}</div>
  const problem = setups['patient-form'].problem
  return (
    <Current value={{ setups, reload }}>
      {problem && problem !== 'unreachable' && <div className="content"><div className="notice" role="status"><p>{t(`setup.problem.${problem}`)}</p></div></div>}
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
 * The setup for one screen, as it was when the screen opened. Without a field list, nobody knows
 * what the clinic requires, so a screen that needs it shows `unreachable` instead.
 */
export function useScreenSetup() {
  const { setups, reload } = useSetups()
  const [opened, setOpened] = useState(setups)
  const form = opened['patient-form']
  useEffect(() => {
    if (form.problem === 'unreachable' && setups['patient-form'].problem !== 'unreachable') setOpened(setups)
  }, [form, setups])
  return {
    patientFields: form.problem === 'unreachable' ? undefined : patientFields(form.setup),
    unreachable: <div className="content"><ProblemNotice error={new Problem('engine_unreachable')} retry={reload} /></div>,
  }
}
