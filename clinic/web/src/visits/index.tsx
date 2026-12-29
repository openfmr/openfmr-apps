import { match } from '@openfmr/kit'
import { defaultSetup } from './setup'
import { Visit } from './Visit'

export function visitScreen(path: string) {
  const one = match('/visits/:id', path)
  if (one) return <Visit id={one.id!} setup={defaultSetup} />
  return null
}

export { hasUnsavedVisits } from './draft'
