import { later } from '@openfmr/kit'

/** What somebody must know first about a patient. The patient's screen shows it. */
export const PatientSummary = later<{ patientId: string }>(() => import('./Summary'), { quiet: true })
