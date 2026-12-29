import { Page, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect } from 'react'
import { detailsOf } from './details'
import type { FieldSetup } from './fields'
import { refocus } from './focus'
import { PatientForm } from './PatientForm'
import { usePatient } from './usePatient'

export function EditPatient({ id, setup }: { id: string; setup: FieldSetup[] }) {
  const { t } = useText()
  const { saved, error, again } = usePatient(id)
  useEffect(() => refocus(document.querySelector<HTMLElement>('h1')), [saved, error]) // "Try again" is gone
  const before = detailsOf(setup, saved)
  return (
    <Page title={t('patients.edit')} tab={t('patients.edit')} back={{ href: `/patients/${id}`, label: t('patients.back') }}>
      {error !== undefined && <ProblemNotice error={error} retry={again} />}
      {!saved && !error && <p role="status">{t('loading')}</p>}
      {saved && <PatientForm setup={setup} start={{ id, version: saved.version, read: saved.read, before, typed: before, tried: [] }} />}
    </Page>
  )
}
