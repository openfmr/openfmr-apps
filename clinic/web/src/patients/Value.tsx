import { formatDate, useText } from '@openfmr/kit'
import { yesNo } from './details'
import type { FieldSetup } from './fields'

/** Shows what is recorded in a field. */
export function Value({ field: { kind, options }, value }: { field: FieldSetup; value: string }) {
  const { t, language } = useText()
  if (!value) return <span className="hint">{t('patients.notRecorded')}</span>
  if (kind === 'date') return formatDate(value, language)
  const option = (kind === 'yesNo' ? yesNo : options)?.find((o) => o.value === value)
  if (option) return t(option.label)
  // Each line has its own direction. A phone number has none, and must not be turned around.
  return value.split('\n').map((line, i) => <div key={i}><bdi>{line}</bdi></div>)
}
