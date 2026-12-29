import { Title, useText } from '@openfmr/kit'

export function Visit(_: { id: string }) {
  const { t } = useText()
  return <><Title>{t('visits.one')}</Title><p>{t('soon')}</p></>
}
