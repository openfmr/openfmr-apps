import { formatDate, useText } from '@openfmr/kit'
import type { FieldSetup } from './fields'
import { useWords } from './useWords'
import { yesNo } from './values'

/** Shows what is recorded in a field. */
export function Value({ field: { kind, options }, value }: { field: FieldSetup; value: string }) {
  const { t, language } = useText()
  const words = useWords()
  if (!value) return <span className="hint">{t('patients.notRecorded')}</span>
  if (kind === 'date') return formatDate(value, language)
  const option = (kind === 'yesNo' ? yesNo : options)?.find((o) => o.value === value)
  if (option) return <bdi>{words(option.label)}</bdi>
  // Each line has its own direction. A phone number has none, and must not be turned around.
  return value.split('\n').map((line, i) => <div key={i}><bdi>{line}</bdi></div>)
}
