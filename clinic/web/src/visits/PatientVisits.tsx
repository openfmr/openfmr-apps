import { Panel, useText } from '@openfmr/kit'

/** The visits of one patient, and the way to start one. The patient's screen shows it. */
export function PatientVisits(_: { patientId: string }) {
  const { t } = useText()
  return <Panel title={t('visits.title')}><p>{t('soon')}</p></Panel>
}
