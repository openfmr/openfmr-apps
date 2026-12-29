import { Page, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect } from 'react'
import { detailsOf } from './details'
import { refocus } from './focus'
import type { FormProps } from './index'
import { PatientForm } from './PatientForm'
import { usePatient } from './usePatient'

export default function EditPatient({ id, form, renew }: { id: string } & FormProps) {
  const { t } = useText()
  const { saved, error, again } = usePatient(id)
  useEffect(() => refocus(document.querySelector<HTMLElement>('h1')), [saved, error]) // "Try again" is gone
  // Whoever may not read the answers can't change them either.
  const fields = form.fields.filter((f) => !f.own || !saved?.answersProblem)
  const before = detailsOf(fields, saved?.read)
  return (
    <Page title={t('patients.edit')} tab={t('patients.edit')} back={{ href: `/patients/${id}`, label: t('patients.back') }}>
      {error !== undefined && <ProblemNotice error={error} retry={again} />}
      {!saved && !error && <p role="status">{t('loading')}</p>}
      {saved?.answersProblem && <p className="notice">{t('patients.answersHidden')}</p>}
      {saved && <PatientForm form={{ ...form, fields }} renew={renew} start={{ id, version: saved.version, read: saved.read, answers: saved.answers, before, typed: before, tried: [] }} />}
    </Page>
  )
}
