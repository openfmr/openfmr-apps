import { useMemo, type ReactNode } from 'react'
import { useSetup } from '../setup/InUse'
import { clinicVitals, ownFields, visitForm, type VisitFormSetup } from '../setup/visitForm'
import type { Vital } from '../visits/vitals'
import { answersOf } from './visitAnswers'

/** Opens a visit with the clinic's vital signs and own questions of now. What it requires must be known before anybody types. */
export function WithVisitForm({ visitId, children }: { visitId: string; children: (vitals: Vital[]) => ReactNode }) {
  const { setup, version, unreachable, renew } = useSetup<VisitFormSetup>(visitForm, { now: true })
  const vitals = useMemo(() => clinicVitals(setup), [setup])
  if (unreachable) return unreachable
  answersOf(visitId).open(ownFields(setup), version, renew) // the same each time, so it doesn't matter how often
  return children(vitals)
}
