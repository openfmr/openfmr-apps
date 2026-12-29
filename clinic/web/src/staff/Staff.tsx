import { Page, useText } from '@openfmr/kit'
import './text'

/** Who works in the clinic. Only its place is here so far. */
export default function Staff() {
  const { t } = useText()
  return <Page title={t('staff.title')} tab={t('staff.title')} back={{ href: '/setup', label: t('setup.title') }}><p>{t('soon')}</p></Page>
}
