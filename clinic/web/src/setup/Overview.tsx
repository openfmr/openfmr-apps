import { call, Link, Page, Status, useText } from '@openfmr/kit'
import { useEffect, useState } from 'react'
import { useSetups } from './InUse'
import { kinds } from './kinds'
import '../staff/text'
import './overviewText'
import { draftWaits, type Both } from './setups'

/** Everything that the clinic can set up: what each is for, what is in use, and what still waits to be switched on. */
export default function Overview() {
  const { t } = useText()
  const { setups } = useSetups()
  const [drafts, setDrafts] = useState<Record<string, 'waits' | 'unknown' | undefined>>({})
  useEffect(() => {
    const stop = new AbortController()
    for (const kind of kinds) {
      call<Both<unknown>>('GET', `/api/setup/${kind.name}`, undefined, stop.signal).then(
        (both) => (draftWaits(kind, both) ? 'waits' as const : undefined),
        () => 'unknown' as const,
      ).then((state) => stop.signal.aborted || setDrafts((d) => ({ ...d, [kind.name]: state })))
    }
    return () => stop.abort()
  }, [])
  return (
    <Page title={t('setup.title')} tab={t('setup.title')}>
      <p>{t('setup.how')}</p>
      <table className="table">
        <thead><tr><th scope="col">{t('setup.what')}</th><th scope="col">{t('setup.now')}</th></tr></thead>
        <tbody>
          {kinds.map((k) => (
            <tr key={k.name}>
              <th scope="row"><Link href={`/setup/${k.name}`} aria-describedby={`about-${k.name}`}>{t(k.title)}</Link><p id={`about-${k.name}`} className="hint">{t(`setup.about.${k.name}`)}</p></th>
              <td>
                {t(setups[k.name]?.problem ? 'setup.now.problem' : setups[k.name]?.setup ? 'setup.now.own' : 'setup.now.usual')}
                {drafts[k.name] && <p><Status kind="warn">{t(`setup.draft.${drafts[k.name]}`)}</Status></p>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p><Link href="/setup/staff">{t('staff.title')}</Link></p>
    </Page>
  )
}
