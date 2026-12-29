import { Title, useText } from '@openfmr/kit'
import { PatientVisits } from '../visits/PatientVisits'

export function Patient({ id }: { id: string }) {
  const { t } = useText()
  return (
    <>
      <Title>{t('patients.one')}</Title>
      <p>{t('soon')}</p>
      <PatientVisits patientId={id} />
    </>
  )
}
