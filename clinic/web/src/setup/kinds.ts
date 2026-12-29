import { theme } from '../theme/theme'
import { patientForm } from './patientForm'
import type { Kind } from './setups'
import { visitForm } from './visitForm'

/** Everything that a clinic can set up, in the order of the setup page. */
// Each has its own S, and only EditSetup and its own Editor look inside.
export const kinds: Kind<any>[] = [
  patientForm,
  visitForm,
  theme,
]
