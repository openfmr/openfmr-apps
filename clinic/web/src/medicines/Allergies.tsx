import { Panel, useText } from '@openfmr/kit'
import './text'

/** Only its place is here so far. It must never look as if there were none. */
export default function Allergies(_: { patientId: string }) {
  const { t } = useText()
  return <Panel title={t('medicines.allergies')}><p>{t('medicines.notKept')}</p></Panel>
}
