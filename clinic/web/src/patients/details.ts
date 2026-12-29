import { call, Problem } from '@openfmr/kit'
import { nameFields, type FieldSetup } from './fields'

/** What the form shows and changes, by the ids of its fields. '' means that nothing is recorded. */
export type Details = Record<string, string>
export type Line = { id: string; name: string; birthDate?: string; gender?: string; inactive?: boolean; deceased?: boolean }
export type Saved = Line & { version: string; read: Reading; [field: string]: string | boolean | object | undefined }
/** All that the server knew when it was asked, also what the form doesn't show. It goes back unchanged. */
export type Reading = { [field: string]: unknown }

/** What a form knows about one patient. */
export type Draft = {
  id: string
  version?: string // none while registering
  read?: Reading
  before: Details // the part of `read` that the form shows
  typed: Details
  tried: Details[] // tries to save whose answers never came
}

const each = (fields: FieldSetup[], f: (field: FieldSetup) => string): Details => Object.fromEntries(fields.map((one) => [one.id, f(one)]))

export const detailsOf = (fields: FieldSetup[], saved: Reading = {}) => each(fields, ({ id }) => String(saved[id] ?? ''))
export const same = (a: Details, b: Details) => Object.keys(a).every((id) => a[id] === b[id])

// Some letters and symbols are as blank as a space.
const seen = (text: string) => /[\p{L}\p{N}\p{P}\p{S}]/u.test(text.replace(/[\u115f\u1160\u2800\u3164\uffa0]/g, ''))

/** Spaces and other characters that nobody sees don't count, on the server either. */
export const tidy = (fields: FieldSetup[], d: Details) =>
  each(fields, ({ id, kind }) => {
    const value = d[id]!.trim()
    if (!seen(value)) return ''
    if (kind === 'date') return value.replace(/-(\d)$/, '-0$1').replace(/-+$/, '')
    return kind === 'text' ? value.replace(/\s+/g, ' ') : value
  })

/** The keys of the texts that explain what must be corrected, by field. An odd value from before may stay. */
export function mistakesIn(fields: FieldSetup[], d: Details, before: Details, isNew: boolean) {
  const found: Record<string, string | undefined> = {}
  for (const { id, kind, required, past } of fields) {
    const value = d[id]!
    if (!value) {
      if (required) found[id] = 'patients.needed'
    } else if (value === before[id]) continue
    else if (kind === 'number' && !/^-?\d+(\.\d+)?$/.test(value)) found[id] = 'patients.numberWrong'
    else if (kind === 'date') found[id] = wrongDate(value, past)
  }
  const named = (from: Details) => nameFields.some((id) => from[id])
  const first = fields.find((f) => nameFields.includes(f.id))
  if (first && !named(d) && (isNew || named(before))) found[first.id] = nameFields.every((id) => id in d) ? 'patients.nameNeeded' : 'patients.needed'
  return found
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
export const digits = (text: string) =>
  [...text].map((c) => {
    if (!isDigit(c.codePointAt(0)!)) return ''
    // Each script has its ten digits in a row.
    let before = 0
    while (isDigit(c.codePointAt(0)! - before - 1)) before++
    return before % 10
  }).join('')
const isDigit = (code: number) => /\p{Nd}/u.test(String.fromCodePoint(code))

export const yesNo = [{ value: 'yes', label: 'patients.yes' }, { value: 'no', label: 'patients.no' }]

export const read = (id: string, signal?: AbortSignal) => call<Saved>('GET', `/api/patients/${id}`, undefined, signal)

/** Sends the shown fields. One that is not sent stays as it is; an empty one is removed. */
const request = ({ version, read, typed, tried }: Draft, fields: FieldSetup[]) => {
  const shown = (d: Details) => each(fields, (f) => d[f.id]!)
  return { ...shown(typed), version, read, tried: tried.map(shown) }
}
export const store = (draft: Draft, fields: FieldSetup[]) => call<Saved>('PUT', `/api/patients/${draft.id}`, request(draft, fields))

/**
 * After somebody else changed the patient: how the form goes on. Only the server can tell which
 * of several phones was corrected and which was there all the time. `gone` are the fields whose
 * value was removed.
 */
export async function compare(draft: Draft, setup: FieldSetup[], fields: FieldSetup[]): Promise<{ draft: Draft; gone: string[] }> {
  const { version, read, typed, gone } = await call<{ version: string; read: Reading; typed: Reading; gone: string[] }>('POST', `/api/patients/${draft.id}/compare`, request(draft, fields))
  return { draft: { id: draft.id, version, read, before: detailsOf(setup, read), typed: detailsOf(setup, typed), tried: [] }, gone }
}

export const duplicates = async (d: Details, signal?: AbortSignal) =>
  (await call<{ patients: Line[] }>('POST', '/api/patients/duplicates', Object.fromEntries(Object.entries(d).filter(([, v]) => v)), signal)).patients

export const isProblem = (e: unknown, code: string) => e instanceof Problem && e.code === code
