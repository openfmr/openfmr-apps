import { useText } from '@openfmr/kit'

/** The visits of one patient, and the way to start one. The patient's screen shows it. */
export function PatientVisits(_: { patientId: string }) {
  const { t } = useText()
  return <section><h2>{t('visits.title')}</h2><p>{t('soon')}</p></section>
}
