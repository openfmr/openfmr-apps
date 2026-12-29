import { later, match } from '@openfmr/kit'
import { defaultSetup, type Setup } from './setup'

// A large part, and nobody needs it to find a patient.
const Visit = later<{ id: string; setup: Setup }>(() => import('./Visit'))

export function visitScreen(path: string) {
  const one = match('/visits/:id', path)
  if (one) return <Visit id={one.id!} setup={defaultSetup} />
  return null
}

export { hasUnsavedVisits } from './draft'
