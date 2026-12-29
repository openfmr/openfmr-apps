import type { FieldSetup } from './fields'

// Some letters and symbols are as blank as a space.
const seen = (text: string) => /[\p{L}\p{N}\p{P}\p{S}]/u.test(text.replace(/[\u115f\u1160\u2800\u3164\uffa0]/g, ''))

/** Spaces and other characters that nobody sees don't count, on the server either. */
export function tidyValue({ kind }: FieldSetup, typed = '') {
  const value = typed.trim()
  if (!seen(value)) return ''
  if (kind === 'date') return value.replace(/-(\d)$/, '-0$1').replace(/-+$/, '')
  if (kind === 'number') return plainNumber(value)
  return kind === 'text' ? value.replace(/\s+/g, ' ') : value
}

/** A number in the digits of any script. "1,000" stays as it is, and is refused: it is a thousand to some and one to others. */
const plainNumber = (typed: string) =>
  typed
    .replace(/[\u061c\u200e\u200f]/g, '') // marks for the direction of writing
    .replace(/\p{Nd}/gu, digits)
    .replace(/[−–]/g, '-')
    .replace(/٫|[,،，](?!\d{3}$)/g, '.')
    .replace(/^(-?)\./, '$10.')
    .replace(/\.$/, '')
    .replace(/^(-?)0+(?=\d)/, '$1')

/** The key of the text that explains what must be corrected in a tidy value. */
export function mistakeIn({ kind, required, past }: FieldSetup, value: string) {
  if (!value) return required ? 'patients.needed' : undefined
  if (kind === 'number' && (value.length > 20 || !/^-?\d+(\.\d+)?$/.test(value))) return 'patients.numberWrong'
  return kind === 'date' ? wrongDate(value, past) : undefined
}

function wrongDate(value: string, past?: boolean) {
  const [year = '', month, day] = value.split('-')
  if (!year) return 'patients.yearNeeded'
  if (day && !month) return 'patients.monthNeeded'
  const date = new Date(`${year}-${month ?? '01'}-${day ?? '01'}T00:00:00Z`)
  // A year far away usually comes from another calendar.
  const possible = /^\d{4}$/.test(year) && year >= '1850' && !Number.isNaN(+date) && date.getUTCDate() === Number(day ?? 1)
  return possible && !(past && +date > Date.now() + 86_400_000) ? undefined : 'patients.dateWrong'
}

/** Keeps digits only, and turns those of any script into 0 to 9. */
export function digits(text: string) {
  return [...text].map((c) => {
    if (!isDigit(c.codePointAt(0)!)) return ''
    // Each script has its ten digits in a row.
    let before = 0
    while (isDigit(c.codePointAt(0)! - before - 1)) before++
    return before % 10
  }).join('')
}
const isDigit = (code: number) => /\p{Nd}/u.test(String.fromCodePoint(code))

export const yesNo = [{ value: 'yes', label: 'patients.yes' }, { value: 'no', label: 'patients.no' }]
