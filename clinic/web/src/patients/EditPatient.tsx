import { Page, ProblemNotice, useText } from '@openfmr/kit'
import { detailsOf } from './details'
import { shown, type FieldSetup } from './fields'
import { PatientForm } from './PatientForm'
import { usePatient } from './usePatient'

export function EditPatient({ id, setup }: { id: string; setup: FieldSetup[] }) {
  const { t } = useText()
  const { saved, error, again } = usePatient(id)
  const read = detailsOf(shown(setup), saved)
  return (
    <Page title={t('patients.edit')} tab={t('patients.edit')} back={{ href: `/patients/${id}`, label: t('patients.back') }}>
      {error !== undefined && <ProblemNotice error={error} retry={again} />}
      {!saved && !error && <p role="status">{t('loading')}</p>}
      {saved && <PatientForm setup={setup} start={{ id, version: saved.version, before: read, typed: read, sent: [] }} />}
    </Page>
  )
}
