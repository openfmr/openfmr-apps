import { Choice, Field, LongField, useText } from '@openfmr/kit'
import { yesNo } from './details'
import type { FieldSetup } from './fields'
import { PartialDate } from './PartialDate'

/** Shows the right control for a field of the setup. */
export function OneField({ field, value, error, onChange }: { field: FieldSetup; value: string; error?: string; onChange: (value: string) => void }) {
  const { t } = useText()
  const { kind, keys, options = [] } = field
  const label = t(field.label)
  if (kind === 'date') return <PartialDate label={label} value={value} error={error} onChange={onChange} />
  if (kind === 'choice' || kind === 'yesNo') {
    return <Choice label={label} value={value} error={error} onChange={onChange} options={(kind === 'yesNo' ? yesNo : options).map((o) => ({ value: o.value, label: t(o.label) }))} />
  }
  const common = {
    label, value, error,
    onChange: (e: { target: { value: string } }) => onChange(e.target.value),
    'aria-required': field.required,
    autoComplete: 'off', // browsers must not remember patients
    spellCheck: false,
  }
  if (kind === 'longText') return <LongField {...common} maxLength={1000} rows={3} />
  return <Field {...common} maxLength={200} inputMode={kind === 'number' ? 'decimal' : keys} />
}
