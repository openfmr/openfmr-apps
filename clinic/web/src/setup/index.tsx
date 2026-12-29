import { later, UsualFont } from '@openfmr/kit'
import { may } from '../rights'
import { kinds } from './kinds'
import type { Kind } from './setups'

// Only administrators need these, so nobody else waits for them.
const EditSetup = later<{ kind: Kind<any> }>(() => import('./EditSetup'))
const Overview = later(() => import('./Overview'))

export function setupScreen(path: string) {
  if (path === '/setup') return <UsualFont><Overview /></UsualFont>
  const kind = kinds.find((k) => path === `/setup/${k.name}`)
  if (!kind) return null
  const edit = <EditSetup kind={kind} />
  return kind.name === 'theme' ? <UsualFont>{edit}</UsualFont> : edit
}

export { Setups } from './InUse'

/** Whether to offer the setup at all: to whoever may change a part of it. */
export const maySetUp = (rights?: string) => kinds.some(({ recordType }) => may(rights, 'u', recordType))
