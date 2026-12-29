import { Choice, Field, LongField, useText } from '@openfmr/kit'
import { useState } from 'react'
import type { FieldSetup } from './fields'
import { PartialDate } from './PartialDate'
import { useWords } from './useWords'
import { yesNo } from './values'

/** Shows the right control for a field of the setup. */
export function OneField({ field, value, error, readOnly, onChange }: { field: FieldSetup; value: string; error?: string; readOnly?: boolean; onChange: (value: string) => void }) {
  const { t } = useText()
  const { kind, keys, required, options = [] } = field
  const words = useWords()
  const label = required ? t('patients.required', { field: words(field.label) }) : words(field.label)
  // Once something was chosen, it can be taken back.
  const [chosen, setChosen] = useState(false)
  if (value && !chosen) setChosen(true)
  if (kind === 'date') return <PartialDate readOnly={readOnly} label={label} value={value} error={error} onChange={onChange} />
  if (kind === 'choice' || kind === 'yesNo') {
    const all = [...(kind === 'yesNo' ? yesNo : options), ...(chosen && !required ? [{ value: '', label: 'patients.notRecorded' }] : [])]
    return <Choice {...{ label, value, error, required, readOnly, onChange }} options={all.map((o) => ({ value: o.value, label: words(o.label) }))} />
  }
  const common = {
    label, value, error, readOnly,
    onChange: (e: { target: { value: string } }) => onChange(e.target.value),
    'aria-required': required,
    autoComplete: 'off', // browsers must not remember patients
    spellCheck: false,
  }
  if (kind === 'longText') return <LongField {...common} maxLength={1000} rows={3} />
  return <Field {...common} maxLength={200} inputMode={kind === 'number' ? 'decimal' : keys} />
}
