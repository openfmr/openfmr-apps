/** What a clinic wrote, by the code of the language. */
export type Words = Record<string, string>
/** The key of a text of the app, or the clinic's own words. */
export type Label = string | Words

/** One field of a form. The form, its checks, the facts and the comparison after a conflict all follow it. */
export type FieldSetup = {
  /** For a field of the app also its name in what is sent to the server. */
  id: string
  kind: 'text' | 'longText' | 'date' | 'choice' | 'number' | 'yesNo'
  label: Label
  required?: boolean
  /** Not in the form. What is recorded stays as it is, and is still shown. */
  hidden?: boolean
  /** For a choice. */
  options?: { value: string; label: Label }[]
  /** For a text: which keys a phone should offer. */
  keys?: 'tel' | 'email'
  /** For a date: it can't be in the future. */
  past?: boolean
  /** Made by the clinic. Its answers are kept apart from what the app knows. */
  own?: boolean
}

/** A field in a clinic's setup. Only one that the clinic made has a kind, and its random id never changes. */
export type SetupField = {
  id: string
  kind?: FieldSetup['kind']
  label?: Words
  options?: { id: string; label: Words }[]
  hidden?: boolean
  required?: boolean
}

/** An answer as the server keeps it, with its question, so that it can be read after the question is gone. */
export type Answer = { id: string; kind: FieldSetup['kind']; question: Words; value: string; choice?: Words }
export type Values = Record<string, string>

export const ownField = ({ id, kind, label = {}, options, hidden, required }: SetupField): FieldSetup => ({
  id, kind: kind!, label, hidden, required, own: true,
  options: options?.map((o) => ({ value: o.id, label: o.label })),
})

/** The fields with everything that was answered: also questions and choices that the clinic took out since. */
export function withAnswers(fields: FieldSetup[], answers: Answer[]): FieldSetup[] {
  const chosen = ({ choice, value }: Answer) => (choice ? [{ value, label: choice }] : [])
  return [
    ...fields.map((f) => {
      const answer = f.own && answers.find((a) => a.id === f.id)
      return answer && !f.options?.some((o) => o.value === answer.value) ? { ...f, options: [...(f.options ?? []), ...chosen(answer)] } : f
    }),
    ...answers.filter((a) => !fields.some((f) => f.id === a.id)).map((a) => ({ id: a.id, kind: a.kind, label: a.question, options: chosen(a), hidden: true, own: true })),
  ]
}

export const valuesOf = (answers: Answer[]): Values => Object.fromEntries(answers.map((a) => [a.id, a.value]))
