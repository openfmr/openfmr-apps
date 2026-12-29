import { Page, useText } from '@openfmr/kit'

export function NewPatient() {
  const { t } = useText()
  return <Page title={t('patients.new')}><p>{t('soon')}</p></Page>
}
