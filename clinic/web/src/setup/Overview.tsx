import { call, Link, Page, Panel, Status, useText } from '@openfmr/kit'
import { useEffect, useState } from 'react'
import { useSetups } from './InUse'
import type { AppointmentSetup } from './appointments'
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
      <BeforeBooking zone={!!(setups.appointments?.setup as Partial<AppointmentSetup> | undefined)?.zone} />
      <p>{t('setup.how')} {t('setup.elsewhere')}</p>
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

/** What is still missing before somebody can be booked. Nothing once it is there, or while nobody knows. */
function BeforeBooking({ zone }: { zone: boolean }) {
  const { t } = useText()
  const [who, setWho] = useState<boolean>()
  useEffect(() => {
    const stop = new AbortController()
    call<{ people: { bookable?: boolean }[] }>('GET', '/api/staff', undefined, stop.signal).then(({ people }) => setWho(people.some((p) => p.bookable)), () => {})
    return () => stop.abort()
  }, [])
  if (who === undefined || (who && zone)) return null
  const step = (name: 'who' | 'zone', href: string, done: boolean) => (
    <li><Link href={href}>{t(`setup.first.${name}`)}</Link>{done && <> <Status kind="ok">{t('setup.first.done')}</Status></>}<p className="hint">{t(`setup.first.${name}Hint`)}</p></li>
  )
  return (
    <Panel title={t('setup.first')}>
      <ol>
        {step('who', '/setup/staff', who)}
        {step('zone', '/setup/appointments', zone)}
        <li><Link href="/appointments/new">{t('setup.first.book')}</Link></li>
      </ol>
    </Panel>
  )
}
