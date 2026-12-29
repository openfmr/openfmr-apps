import { Page, useText } from '@openfmr/kit'

export function Visit(_: { id: string }) {
  const { t } = useText()
  return <Page title={t('visits.one')}><p>{t('soon')}</p></Page>
}
