import { Link, Page, Panel, ProblemNotice, useText } from '@openfmr/kit'
import { PatientVisits } from '../visits/PatientVisits'
import { detailsOf } from './details'
import { shown, type FieldSetup } from './fields'
import { States } from './People'
import { usePatient } from './usePatient'
import { Value } from './Value'

export function Patient({ id, setup }: { id: string; setup: FieldSetup[] }) {
  const { t } = useText()
  const { saved, error, again } = usePatient(id)
  const back = { href: '/', label: t('patients.title') }
  if (error !== undefined) return <Page title={t('patients.one')} tab={t('patients.one')} back={back}><ProblemNotice error={error} retry={again} /></Page>
  // The title takes the focus when it appears, so it waits for the name.
  if (!saved) return <div className="content"><p role="status">{t('loading')}</p></div>
  const details = detailsOf(setup, saved)
  // Something recorded is never kept from view, even if the form no longer asks for it.
  const fields = setup.filter((f) => shown(setup).includes(f) || details[f.id])
  return (
    <Page title={<bdi>{saved.name || t('patients.noName')}</bdi>} tab={t('patients.one')} back={back} actions={<Link className="button other" href={`/patients/${id}/edit`}>{t('patients.edit')}</Link>}>
      <Panel title={t('patients.details')} actions={<States of={saved} />}>
        <dl className="facts">
          {fields.map((f) => <div key={f.id}><dt>{t(f.label)}</dt><dd><Value field={f} value={details[f.id]!} /></dd></div>)}
        </dl>
      </Panel>
      <PatientVisits patientId={id} />
    </Page>
  )
}
