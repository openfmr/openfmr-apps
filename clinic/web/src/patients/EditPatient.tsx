import { Page, ProblemNotice, useText } from '@openfmr/kit'
import { useState } from 'react'
import { detailsOf } from './details'
import { keptFor } from './draft'
import { shown, type FieldSetup } from './fields'
import { PatientForm } from './PatientForm'
import { usePatient } from './usePatient'

export function EditPatient({ id, setup }: { id: string; setup: FieldSetup[] }) {
  const { t } = useText()
  const [kept] = useState(() => keptFor(id))
  const { saved, error, again } = usePatient(id, !kept)
  const read = detailsOf(shown(setup), saved)
  const start = kept ?? (saved && { id, version: saved.version, before: read, typed: read, sent: [] })
  return (
    <Page title={t('patients.edit')} back={{ href: `/patients/${id}`, label: t('patients.back') }}>
      {error !== undefined && <ProblemNotice error={error} retry={again} />}
      {!start && !error && <p role="status">{t('loading')}</p>}
      {start && <PatientForm setup={setup} place={id} start={start} resumed={!!kept} />}
    </Page>
  )
}
