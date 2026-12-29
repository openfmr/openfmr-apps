import { match } from '@openfmr/kit'
import { Visit } from './Visit'

export function visitScreen(path: string) {
  const one = match('/visits/:id', path)
  if (one) return <Visit id={one.id!} />
  return null
}
