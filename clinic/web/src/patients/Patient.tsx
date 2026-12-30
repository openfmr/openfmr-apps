import { Link, Page, Panel, ProblemNotice, useText } from '@openfmr/kit'
import { withAnswers } from '../forms/fields'
import { useWords } from '../forms/useWords'
import { Value } from '../forms/Value'
import { NextAppointments } from '../appointments'
import { Allergies } from '../medicines'
import { useSetup } from '../setup/InUse'
import { patientFields, patientForm, type PatientFormSetup } from '../setup/patientForm'
import { PatientSummary } from '../summary'
import { PatientVisits } from '../visits/PatientVisits'
import { detailsOf } from './details'
import { shown } from './fields'
import { States } from './People'
import { usePatient } from './usePatient'

export function Patient({ id }: { id: string }) {
  const { t } = useText()
  const words = useWords()
  // Without the clinic's own form the patient is still shown, in the usual order.
  const { setup } = useSetup<PatientFormSetup>(patientForm)
  const { saved, error, again } = usePatient(id)
  const back = { href: '/', label: t('patients.title') }
  if (error !== undefined) return <Page title={t('patients.one')} tab={t('patients.one')} back={back}><ProblemNotice error={error} retry={again} /></Page>
  // The title takes the focus when it appears, so it waits for the name.
  if (!saved) return <div className="content"><p role="status">{t('loading')}</p></div>
  const all = withAnswers(patientFields(setup), saved.answers)
  const details = detailsOf(all, saved.read)
  // Something recorded is never kept from view, even if the form no longer asks for it.
  const fields = all.filter((f) => shown(all).includes(f) || details[f.id])
  return (
    <Page title={<bdi>{saved.name || t('patients.noName')}</bdi>} tab={t('patients.one')} back={back} actions={<Link className="button other" href={`/patients/${id}/edit`}>{t('patients.edit')}</Link>}>
      <Allergies patientId={id} />
      <Panel title={t('patients.details')} actions={<States of={saved} />}>
        <dl className="facts">
          {fields.map((f) => <div key={f.id}><dt>{words(f.label)}</dt><dd><Value field={f} value={details[f.id]!} /></dd></div>)}
        </dl>
      </Panel>
      <PatientSummary patientId={id} />
      <NextAppointments patientId={id} />
      <PatientVisits patientId={id} />
    </Page>
  )
}
