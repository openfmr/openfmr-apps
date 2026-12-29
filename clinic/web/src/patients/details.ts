import { call, Problem } from '@openfmr/kit'
import { nameFields, type FieldSetup } from './fields'

/** What the form shows and changes, by the ids of its fields. '' means that nothing is recorded. */
export type Details = Record<string, string>
export type Line = { id: string; name: string; birthDate?: string; gender?: string }
export type Saved = Line & { version: string; [field: string]: string | undefined }

const each = (fields: FieldSetup[], f: (field: FieldSetup) => string): Details => Object.fromEntries(fields.map((one) => [one.id, f(one)]))

export const detailsOf = (fields: FieldSetup[], saved: Partial<Saved> = {}) => each(fields, ({ id }) => saved[id] ?? '')
export const same = (a: Details, b: Details) => Object.keys(a).every((id) => a[id] === b[id])

/** Spaces that nobody sees don't count, on the server either. */
export const tidy = (fields: FieldSetup[], d: Details) =>
  each(fields, ({ id, kind }) => {
    const value = d[id]!.trim()
    if (kind === 'date') return value.replace(/-(\d)$/, '-0$1').replace(/-+$/, '')
    return kind === 'text' ? value.replace(/\s+/g, ' ') : value
  })

/** Joins what someone typed with what someone else saved since: only the typed fields stay typed. */
export const merge = (typed: Details, before: Details, now: Details): Details =>
  Object.fromEntries(Object.keys(typed).map((id) => [id, typed[id] === before[id] ? now[id]! : typed[id]!]))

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
  text.replace(/\D/g, (c) => {
    if (!/\p{Nd}/u.test(c)) return ''
    const code = c.charCodeAt(0)
    // Each script has its ten digits in a row, which begins at a code that ends in 0 or 6.
    return String((code & 15) - (/\p{Nd}/u.test(String.fromCharCode(code & ~15)) ? 0 : 6))
  })

export const yesNo = [{ value: 'yes', label: 'patients.yes' }, { value: 'no', label: 'patients.no' }]

const filled = (d: Details) => Object.fromEntries(Object.entries(d).filter(([, v]) => v))

export const read = (id: string, signal?: AbortSignal) => call<Saved>('GET', `/api/patients/${id}`, undefined, signal)
/** A field that is not sent stays as it is; an empty one is removed. */
export const store = (id: string, version: string | undefined, d: Details) =>
  call<Saved>('PUT', `/api/patients/${id}`, version === undefined ? filled(d) : { ...d, version })
export const duplicates = async (d: Details, signal?: AbortSignal) =>
  (await call<{ patients: Line[] }>('POST', '/api/patients/duplicates', filled(d), signal)).patients

export const isProblem = (e: unknown, code: string) => e instanceof Problem && e.code === code
