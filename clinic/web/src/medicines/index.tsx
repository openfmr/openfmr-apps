import { later } from '@openfmr/kit'

/** What the patient must not get. It stands at the top of the patient and of each visit. */
export const Allergies = later<{ patientId: string }>(() => import('./Allergies'), { quiet: true })
