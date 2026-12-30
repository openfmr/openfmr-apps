// What several parts of a screen show, such as the allergies at the top and next to a prescription.
// All of them see the same, and it is forgotten as soon as none of them is open.
import { call } from '@openfmr/kit'
import { useMemo, useSyncExternalStore } from 'react'

export type Allergy = { id: string; version?: string; /** Empty if another program recorded it without words. */ to: string; reaction?: string; severity?: 'low' | 'high' | 'unknown'; certain?: boolean; state?: 'active' | 'over' | 'mistake'; recorded?: string; by?: string }
/** An empty list alone never means that there are none. */
export type Known = { state: 'none' | 'not_asked' | 'recorded'; asked?: { id: string; version: string; recorded?: string; by?: string }; allergies: Allergy[]; maySave?: boolean }
export type Prescription = {
  id: string; version?: string; medicine: string; how?: string; howUnread?: boolean; note?: string
  state?: 'active' | 'stopped' | 'finished' | 'unclear' | 'forbidden'
  stopReason?: string; stoppedBy?: string; stopped?: string; recorded?: string; by?: string
  despite?: string[]; despiteUnread?: boolean; despiteReason?: string
  /** The allergies that fit it, and for which nobody gave a reason. */
  matches?: string[]
  unchecked?: boolean
}
export type Prescribed = { prescriptions: Prescription[]; maySave?: boolean; partial?: boolean }

/** After an error there is no value, because an old one could be wrong by now. */
type State<T> = { value?: T; error?: unknown }
type Entry = { state: State<unknown>; asked: number; listeners: Set<() => void> }

const entries = new Map<string, Entry>()

function set(entry: Entry, state: State<unknown>) {
  entry.state = state
  for (const tell of entry.listeners) tell()
}

/** Reads it again, if anybody shows it. Of several answers the last question counts. */
export async function reload(address: string) {
  const entry = entries.get(address)
  if (!entry) return
  const mine = ++entry.asked
  const state = await call('GET', address).then((value): State<unknown> => ({ value }), (error): State<unknown> => ({ error: error ?? new Error() }))
  if (mine === entry.asked) set(entry, state)
}

/** Shows what an answer to a change said, instead of asking again. */
export function put(address: string, value: unknown) {
  const entry = entries.get(address)
  if (!entry) return
  entry.asked++
  set(entry, { value })
}

const nothing = {}

export function useShared<T>(address: string): State<T> {
  const [subscribe, snapshot] = useMemo(() => [
    (tell: () => void) => {
      const entry = entries.get(address) ?? { state: nothing, asked: 0, listeners: new Set<() => void>() }
      entries.set(address, entry)
      entry.listeners.add(tell)
      if (entry.listeners.size === 1) void reload(address)
      return () => {
        entry.listeners.delete(tell)
        if (!entry.listeners.size) entries.delete(address)
      }
    },
    () => (entries.get(address)?.state ?? nothing) as State<T>,
  ], [address])
  return useSyncExternalStore(subscribe, snapshot)
}

export const allergiesOf = (patientId: string) => `/api/patients/${patientId}/allergies`
export const prescriptionsOf = (patientId: string) => `/api/patients/${patientId}/prescriptions`
