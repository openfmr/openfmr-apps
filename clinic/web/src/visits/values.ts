// Reads and shows what people type.
import { unitsOf, type Limits, type Vital } from './setup'

/** Turns a digit of any script into 0 to 9. In Unicode, digits always come in runs of ten. */
function digit(c: string) {
  const code = c.codePointAt(0)!
  let first = code
  while (/\p{Nd}/u.test(String.fromCodePoint(first - 1))) first--
  return String((code - first) % 10)
}

/**
 * Turns typed text into a number such as "37.0", or null if it isn't one. It accepts a comma
 * and the digits of every script, and keeps the zeros at the end.
 */
export function readNumber(typed: string): string | null {
  const plain = typed
    .replace(/[\s\u061c\u200e\u200f]/g, '')
    .replace(/\p{Nd}/gu, digit)
    .replace(/[,٫،，．]/g, '.')
  const parts = /^(\d*)(?:\.(\d*))?$/.exec(plain)
  if (!parts || !(parts[1] || parts[2]) || plain.length > 9) return null
  return (parts[1]!.replace(/^0+(?=\d)/, '') || '0') + (parts[2] ? `.${parts[2]}` : '')
}

const outside = (n: number, limits: Limits) => n < limits.min || n > limits.max

export type Checked = { value: string; lowerValue?: string; unusual: boolean } | { mistake: string }

export const hasLower = (vital: Vital) => vital.units.some((u) => u.lower)

/** `mistake` is the key of a text. */
export function checkVital(vital: Vital, typed: { value: string; lowerValue: string; unit: string }): Checked {
  const unit = unitsOf(vital, typed.unit).find((u) => u.code === typed.unit)
  if (!unit) return { mistake: 'visits.wrongUnit' }
  if (unit.lower && !(typed.value.trim() && typed.lowerValue.trim())) return { mistake: 'visits.both' }
  const value = readNumber(typed.value)
  if (value === null) return { mistake: 'visits.notNumber' }
  if (!unit.lower) {
    if (outside(+value, unit.impossible)) return { mistake: 'visits.impossible' }
    return { value, unusual: outside(+value, unit.unusual) }
  }
  const lowerValue = readNumber(typed.lowerValue)
  if (lowerValue === null) return { mistake: 'visits.notNumber' }
  if (outside(+value, unit.impossible) || outside(+lowerValue, unit.lower.impossible)) return { mistake: 'visits.impossible' }
  if (+lowerValue >= +value) return { mistake: 'visits.swapped' }
  return { value, lowerValue, unusual: outside(+value, unit.unusual) || outside(+lowerValue, unit.lower.unusual) }
}

/** A moment in the user's time zone, written the way of their language and region. */
export function formatMoment(moment: string, language: string) {
  const at = new Date(moment)
  if (!moment.includes('T') || Number.isNaN(+at)) return moment
  const region = navigator.languages.find((l) => l.split('-')[0] === language.split('-')[0]) ?? language
  return new Intl.DateTimeFormat(region, { dateStyle: 'medium', timeStyle: 'short' }).format(at)
}
