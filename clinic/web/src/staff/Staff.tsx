import { Link, Page, ProblemNotice, Status, useText } from '@openfmr/kit'
import { usePeople } from './people'
import './text'

/** Who works in the clinic. */
export default function Staff() {
  const { t, language } = useText()
  const { people, error, again } = usePeople()
  const sorted = people?.toSorted((a, b) => Number(a.left) - Number(b.left) || a.name.localeCompare(b.name, language))
  return (
    <Page title={t('staff.title')} tab={t('staff.title')} back={{ href: '/setup', label: t('setup.title') }} actions={<Link className="button main" href="/setup/staff/new">{t('staff.add')}</Link>}>
      <p>{t('staff.about')}</p>
      {error !== undefined ? <ProblemNotice error={error} retry={again} /> : !sorted ? <p role="status">{t('loading')}</p> : sorted.length === 0 ? <p>{t('staff.nobody')}</p> : (
        <table className="table">
          <thead><tr><th scope="col">{t('staff.name')}</th><th scope="col">{t('staff.work')}</th><th scope="col">{t('staff.bookable')}</th><th scope="col">{t('staff.login')}</th></tr></thead>
          <tbody>
            {sorted.map((p) => (
              <tr key={p.id}>
                <th scope="row"><Link href={`/setup/staff/${p.id}`}><bdi>{p.name || t('patients.noName')}</bdi></Link>{p.left && <> <Status>{t('staff.left')}</Status></>}</th>
                <td><bdi>{p.work}</bdi></td>
                <td>{t(p.bookable ? 'staff.yes' : 'staff.no')}</td>
                <td>{p.login ? t('staff.yes') : <Status kind={p.left ? 'plain' : 'warn'}>{t('staff.no')}</Status>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Page>
  )
}
