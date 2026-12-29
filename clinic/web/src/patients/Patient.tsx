import { Page, useText } from '@openfmr/kit'
import { PatientVisits } from '../visits/PatientVisits'

export function Patient({ id }: { id: string }) {
  const { t } = useText()
  return (
    <Page title={t('patients.one')}>
      <p>{t('soon')}</p>
      <PatientVisits patientId={id} />
    </Page>
  )
}
