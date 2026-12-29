import { Page, useText } from '@openfmr/kit'

export function EditPatient(_: { id: string }) {
  const { t } = useText()
  return <Page title={t('patients.edit')}><p>{t('soon')}</p></Page>
}
