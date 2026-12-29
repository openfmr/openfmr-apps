import { later, UsualFont } from '@openfmr/kit'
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

/**
 * Whether to offer the setup at all. The engine decides who may change it; this only leaves out
 * a place that would not work. If the rights are not known, it is offered.
 */
export const maySetUp = (rights?: string) => !rights || kinds.some(({ recordType }) =>
  rights.split(' ').some((r) => {
    const [, type, may] = /^(?:system|user)\/(\*|[A-Za-z]+)\.(\*|write|[cruds]+)$/.exec(r) ?? []
    return (type === '*' || type === recordType) && (may === '*' || may === 'write' || !!may?.includes('u'))
  }))
