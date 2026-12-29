import { later, Link, Page, UsualFont, useText } from '@openfmr/kit'
import { useSetups } from './InUse'
import { kinds } from './kinds'
import type { Kind } from './setups'

// Only administrators need these, so nobody else waits for them.
const EditSetup = later<{ kind: Kind<any> }>(() => import('./EditSetup'))

export function setupScreen(path: string) {
  if (path === '/setup') return <UsualFont><Overview /></UsualFont>
  const kind = kinds.find((k) => path === `/setup/${k.name}`)
  if (!kind) return null
  const edit = <EditSetup kind={kind} />
  return kind.name === 'theme' ? <UsualFont>{edit}</UsualFont> : edit
}

function Overview() {
  const { t } = useText()
  const { setups } = useSetups()
  return (
    <Page title={t('setup.title')} tab={t('setup.title')}>
      <table className="table">
        <thead><tr><th scope="col">{t('setup.what')}</th><th scope="col">{t('setup.now')}</th></tr></thead>
        <tbody>
          {kinds.map((k) => (
            <tr key={k.name}>
              <th scope="row"><Link href={`/setup/${k.name}`}>{t(k.title)}</Link></th>
              <td>{t(setups[k.name]?.problem ? 'setup.now.problem' : setups[k.name]?.setup ? 'setup.now.own' : 'setup.now.usual')}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Page>
  )
}

export { Setups, useSetup } from './InUse'
export { patientFields } from './setups'
export { patientForm } from './patientForm'

/**
 * Whether to offer the setup at all. The engine decides who may change it; this only leaves out
 * a place that would not work. If the rights are not known, it is offered.
 */
export const maySetUp = (rights?: string) => !rights || kinds.some(({ recordType }) =>
  rights.split(' ').some((r) => {
    const [, type, may] = /^(?:system|user)\/(\*|[A-Za-z]+)\.(\*|write|[cruds]+)$/.exec(r) ?? []
    return (type === '*' || type === recordType) && (may === '*' || may === 'write' || !!may?.includes('u'))
  }))
