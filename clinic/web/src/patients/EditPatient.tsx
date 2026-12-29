import { Title, useText } from '@openfmr/kit'

export function EditPatient(_: { id: string }) {
  const { t } = useText()
  return <><Title>{t('patients.edit')}</Title><p>{t('soon')}</p></>
}
