import { appointments } from './appointments'
import { dashboard } from '../dashboard/kind'
import { theme } from '../theme/theme'
import { patientForm } from './patientForm'
import type { Kind } from './setups'
import { visitForm } from './visitForm'
import { workflow } from './workflow'

/** Everything that a clinic can set up, in the order of the setup page. */
// Each has its own S, and only EditSetup and its own Editor look inside.
export const kinds: Kind<any>[] = [
  patientForm,
  visitForm,
  workflow,
  appointments,
  dashboard,
  theme,
]
