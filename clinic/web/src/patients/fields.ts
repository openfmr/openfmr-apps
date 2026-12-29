/** One field of the patient form. The form, its checks, the patient's facts and the comparison after a conflict all follow it. */
export type FieldSetup = {
  /** Also its name in what is sent to the server. */
  id: string
  kind: 'text' | 'longText' | 'date' | 'choice' | 'number' | 'yesNo'
  /** The key of a text. */
  label: string
  required?: boolean
  /** Not in the form. What is recorded stays as it is, and the patient's screen goes on showing it. */
  hidden?: boolean
  /** For a choice. */
  options?: { value: string; label: string }[]
  /** For a text: which keys a phone should offer. */
  keys?: 'tel' | 'email'
  /** For a date: it can't be in the future. */
  past?: boolean
}

/** The usual setup, in the order of the form. A clinic's own can take its place. */
export const fields: FieldSetup[] = [
  { id: 'givenName', kind: 'text', label: 'patients.givenName' },
  { id: 'familyName', kind: 'text', label: 'patients.familyName' },
  { id: 'birthDate', kind: 'date', label: 'patients.birthDate', past: true },
  {
    id: 'gender', kind: 'choice', label: 'patients.gender',
    options: ['female', 'male', 'other', 'unknown'].map((value) => ({ value, label: `gender.${value}` })),
  },
  { id: 'phone', kind: 'text', label: 'patients.phone', keys: 'tel' },
  { id: 'address', kind: 'longText', label: 'patients.address' },
]

/** One of these is always needed, whatever the setup says. The server insists on it too. */
export const nameFields = ['givenName', 'familyName']

/** The fields of the form. Without any name nobody could be registered, so the names can't both be hidden. */
export function shown(setup: FieldSetup[]) {
  const named = setup.some((f) => !f.hidden && nameFields.includes(f.id))
  return setup.filter((f) => !f.hidden || (!named && nameFields.includes(f.id)))
}
