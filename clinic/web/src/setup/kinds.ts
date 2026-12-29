import { dashboard } from '../dashboard/kind'
import { patientForm } from './patientForm'
import type { Kind } from './setups'

/** Everything that a clinic can set up, in the order of the setup page. */
// Each has its own S, and only EditSetup and its own Editor look inside.
export const kinds: Kind<any>[] = [
  patientForm,
  dashboard,
]
