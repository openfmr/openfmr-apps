import { Title, useText } from '@openfmr/kit'

export function NewPatient() {
  const { t } = useText()
  return <><Title>{t('patients.new')}</Title><p>{t('soon')}</p></>
}
