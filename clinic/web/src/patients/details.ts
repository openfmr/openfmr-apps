import { call, Problem } from '@openfmr/kit'
import type { Answer, FieldSetup, Values } from '../forms/fields'
import { mistakeIn, tidyValue } from '../forms/values'
import { nameFields } from './fields'

/** What the form shows and changes, by the ids of its fields. '' means that nothing is recorded. */
export type Details = Record<string, string>
export type Line = { id: string; name: string; birthDate?: string; gender?: string; inactive?: boolean; deceased?: boolean }
export type Saved = Line & {
  version: string
  read: Reading
  answers: Answer[]
  /** The code of why the answers can't be read, or are not saved although the patient is. */
  answersProblem?: string
}
/** All that the server knew when it was asked, also what the form doesn't show. It goes back unchanged. */
export type Reading = { answers?: Values; [field: string]: unknown }

/** What a form knows about one patient. */
export type Draft = {
  id: string
  version?: string // none while registering
  read?: Reading
  answers: Answer[]
  before: Details // the part of `read` that the form shows
  typed: Details
  tried: Details[] // tries to save whose answers never came
}

const each = (fields: FieldSetup[], f: (field: FieldSetup) => string): Details => Object.fromEntries(fields.map((one) => [one.id, f(one)]))

export const detailsOf = (fields: FieldSetup[], read: Reading = {}) => each(fields, ({ id, own }) => String((own ? read.answers?.[id] : read[id]) ?? ''))
export const same = (a: Details, b: Details) => Object.keys(a).every((id) => a[id] === (b[id] ?? ''))
export const tidy = (fields: FieldSetup[], d: Details) => each(fields, (f) => tidyValue(f, d[f.id]))

/** The keys of the texts that explain what must be corrected, by field. An odd value from before may stay. */
export function mistakesIn(fields: FieldSetup[], d: Details, before: Details, isNew: boolean) {
  const found: Record<string, string | undefined> = {}
  for (const f of fields) if (!d[f.id] || d[f.id] !== before[f.id]) found[f.id] = mistakeIn(f, d[f.id]!)
  const named = (from: Details) => nameFields.some((id) => from[id])
  const first = fields.find((f) => nameFields.includes(f.id))
  if (first && !named(d) && (isNew || named(before))) found[first.id] = nameFields.every((id) => id in d) ? 'patients.nameNeeded' : 'patients.needed'
  return found
}

export const read = (id: string, signal?: AbortSignal) => call<Saved>('GET', `/api/patients/${id}`, undefined, signal)

/** A form as the clinic set it up, and the version of that setup. */
export type Form = { fields: FieldSetup[]; version: string }

/** Sends the shown fields. One that is not sent stays as it is; an empty one is removed. */
const request = ({ version, read, typed, tried }: Draft, fields: FieldSetup[], form?: string) => {
  const sent = (d: Details) => {
    const some = (own: boolean) => each(fields.filter((f) => !!f.own === own), (f) => d[f.id] ?? '')
    return { ...some(false), answers: some(true) }
  }
  return { ...sent(typed), version, form, read, tried: tried.map(sent) }
}
export const store = (draft: Draft, fields: FieldSetup[], form: string) => call<Saved>('PUT', `/api/patients/${draft.id}`, request(draft, fields, form))

/**
 * After somebody else changed the patient: how the form goes on. Only the server can tell which
 * of several phones was corrected and which was there all the time. `gone` are the fields whose
 * value was removed.
 */
export async function compare(draft: Draft, setup: FieldSetup[], fields: FieldSetup[]): Promise<{ draft: Draft; gone: string[] }> {
  const { version, read, typed, gone, answers } = await call<{ version: string; read: Reading; typed: Reading; gone: string[]; answers: Answer[] }>('POST', `/api/patients/${draft.id}/compare`, request(draft, fields))
  return { draft: { id: draft.id, version, read, answers, before: detailsOf(setup, read), typed: { ...draft.typed, ...detailsOf(setup, typed) }, tried: [] }, gone }
}

export const duplicates = async (fields: FieldSetup[], d: Details, signal?: AbortSignal) => {
  const known = fields.filter((f) => !f.own && d[f.id]).map((f) => [f.id, d[f.id]])
  return (await call<{ patients: Line[] }>('POST', '/api/patients/duplicates', Object.fromEntries(known), signal)).patients
}

export const isProblem = (e: unknown, code: string) => e instanceof Problem && e.code === code
