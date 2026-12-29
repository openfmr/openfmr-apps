import { formatDate, Link, Status, useText } from '@openfmr/kit'
import type { Line } from './details'

/** What everybody must notice before they go on with a patient. */
export function States({ of }: { of: Line }) {
  const { t } = useText()
  return <>{of.deceased && <> <Status kind="warn">{t('patients.deceased')}</Status></>}{of.inactive && <> <Status kind="warn">{t('patients.inactive')}</Status></>}</>
}

/** Patients in a table. Their names lead to them, in a new tab if leaving would lose
 * something. Old rows, which wait for an answer to a newer question, lead nowhere. */
export function People({ people, label, newTab, old }: { people: Line[]; label: string; newTab?: boolean; old?: boolean }) {
  const { t, language } = useText()
  return (
    <table className="table" aria-label={label} aria-busy={old}>
      <thead>
        <tr><th scope="col">{t('patients.name')}</th><th scope="col">{t('patients.birthDate')}</th><th scope="col">{t('patients.gender')}</th></tr>
      </thead>
      <tbody>
        {people.map((p) => {
          const name = <bdi>{p.name || t('patients.noName')}</bdi>
          return (
            <tr key={p.id}>
              <td>
                {old ? name : newTab
                  ? <a href={`/patients/${p.id}`} target="_blank" rel="noopener">{name}<span className="hidden"> {t('patients.newTab')}</span></a>
                  : <Link href={`/patients/${p.id}`}>{name}</Link>}
                <States of={p} />
              </td>
              <td>{p.birthDate && formatDate(p.birthDate, language)}</td>
              <td>{p.gender && t(`gender.${p.gender}`)}</td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}
