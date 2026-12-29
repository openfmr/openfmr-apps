import { Page, useText } from '@openfmr/kit'

/** The appointments of a day. Only its place is here so far. */
export default function Day() {
  const { t } = useText()
  return <Page title={t('appointments.title')} tab={t('appointments.title')}><p>{t('soon')}</p></Page>
}
