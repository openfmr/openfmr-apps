import { Field, useText } from '@openfmr/kit'
import { useId } from 'react'
import { digits } from './details'

/** A date of which only the year, or the year and month, may be known. Its value is `year-month-day`. */
export function PartialDate({ label, value, error, readOnly, onChange }: { label: string; value: string; readOnly?: boolean; error?: string; onChange: (value: string) => void }) {
  const { t, language } = useText()
  const id = useId()
  const [year = '', month = '', day = ''] = value.split('-')
  const set = (y: string, m: string, d: string) => onChange(y || m || d ? `${y}-${m}-${d}` : '')
  const monthName = new Intl.DateTimeFormat(language, { month: 'long', timeZone: 'UTC' })
  const number = new Intl.NumberFormat(language)
  const about = { 'aria-invalid': error ? true : undefined, 'aria-describedby': error ? `${id}-error` : undefined }
  return (
    <fieldset className="field choice" aria-describedby={`${id}-hint`}>
      <legend>{label}</legend>
      <p id={`${id}-hint`} className="hint">{t('patients.dateHint')}</p>
      <div className="row">
        <Field label={t('patients.year')} inputMode="numeric" autoComplete="off" size={4} readOnly={readOnly} value={year} onChange={(e) => set(digits(e.target.value).slice(0, 4), month, day)} {...about} />
        <div className="field">
          <label htmlFor={`${id}-month`}>{t('patients.month')}</label>
          <select id={`${id}-month`} autoComplete="off" aria-readonly={readOnly} value={month} onChange={(e) => set(year, e.target.value, day)} {...about}>
            <option value="">{t('patients.notKnown')}</option>
            {Array.from({ length: 12 }, (_, i) => (
              <option key={i} value={String(i + 1).padStart(2, '0')}>{`${number.format(i + 1)} – ${monthName.format(Date.UTC(2000, i))}`}</option>
            ))}
          </select>
        </div>
        <Field label={t('patients.day')} inputMode="numeric" autoComplete="off" size={2} readOnly={readOnly} value={day} onChange={(e) => set(year, month, digits(e.target.value).slice(0, 2))} {...about} />
      </div>
      {error && <p id={`${id}-error`} className="mistake">{error}</p>}
    </fieldset>
  )
}
