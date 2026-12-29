// The answers to the clinic's own questions in a visit, and whether the server has them.
//
// Like the rest of a visit, what is typed lives in memory only and outside the screen, so that
// it is not lost when someone opens another page before it is saved.
import { call, Problem, whenPersonLeaves } from '@openfmr/kit'
import { valuesOf, withAnswers, type Answer, type FieldSetup, type Values } from './fields'
import { mistakeIn, tidyValue } from './values'

// After these nobody knows whether it was saved.
const unsure = ['offline', 'engine_unreachable', 'internal']

export class VisitAnswers {
  /** The clinic's own fields, as the form was when the visit was opened. */
  asked: FieldSetup[] = []
  answers: Answer[] = []
  loaded = false
  /** Only what was typed and is not saved. */
  typed: Values = {}
  /** What a colleague answered meanwhile, where something else was typed. */
  theirs: Values = {}
  error?: unknown
  /** The clinic changed the form while the visit was open. */
  formChanged = false
  private version = ''
  private renew = async () => {}
  private left = new Set<string>()
  private sending: Values = {}
  private tried: Values[] = []
  private running?: Promise<void>
  private listeners = new Set<() => void>()
  private count = 0

  constructor(readonly id: string) {}

  open(asked: FieldSetup[], version: string, renew: () => Promise<void>) {
    this.asked = asked.filter((f) => f.own)
    this.version = version
    this.renew = renew
  }

  /** Fetches what the clinic asks for now, and waits until the screen has it. */
  async renewForm() {
    await this.renew()
    await new Promise((done) => setTimeout(done))
    this.tell()
  }

  subscribe = (f: () => void) => {
    this.listeners.add(f)
    return () => void this.listeners.delete(f)
  }
  snapshot = () => this.count
  private tell() {
    this.count++
    for (const f of this.listeners) f()
  }

  get fields() {
    return withAnswers(this.asked, this.answers)
  }
  saved = (id: string) => this.answers.find((a) => a.id === id)?.value ?? ''
  value = (id: string) => this.typed[id] ?? this.saved(id)

  /** The fields with something typed that is not saved. */
  get unsaved() {
    return this.fields.filter((f) => f.id in this.theirs || (f.id in this.typed && tidyValue(f, this.typed[f.id]) !== this.saved(f.id)))
  }
  /** The labels of required questions without a saved answer. */
  get missing() {
    return this.asked.filter((f) => f.required && !f.hidden && !this.saved(f.id)).map((f) => f.label)
  }
  stateOf(f: FieldSetup) {
    if (f.id in this.sending) return 'saving'
    if (this.unsaved.some((u) => u.id === f.id)) return 'unsaved'
    return this.saved(f.id) ? 'saved' : 'empty'
  }
  /** The key of a text, once the person has left the field. */
  mistake(f: FieldSetup) {
    if (!this.left.has(f.id) || this.stateOf(f) !== 'unsaved') return
    return mistakeIn({ ...f, required: false }, tidyValue(f, this.typed[f.id])) // it is required only at the end
  }

  type(id: string, value: string) {
    this.typed = { ...this.typed, [id]: value }
    this.left.delete(id)
    this.tell()
  }
  leave(id: string) {
    this.left.add(id)
    return this.save()
  }
  useTheirs(id: string) {
    this.drop(this.typed, id)
    this.drop(this.theirs, id)
    this.tell()
  }
  useMine(id: string) {
    this.drop(this.theirs, id)
    return this.leave(id)
  }
  private drop(from: Values, id: string) {
    delete from[id]
  }

  /** Saves what was typed in fields that the person has left. One save at a time, so that they never cross. */
  save(): Promise<void> {
    return (this.running ??= this.run().finally(() => (this.running = undefined)))
  }
  private async run() {
    for (;;) {
      const ready = this.unsaved.filter((f) => this.left.has(f.id) && !(f.id in this.theirs) && !this.mistake(f))
      if (!ready.length) return this.tell()
      const sent = Object.fromEntries(ready.map((f) => [f.id, tidyValue(f, this.typed[f.id])]))
      this.sending = sent
      this.error = undefined
      this.formChanged = false
      this.tell()
      try {
        const { answers } = await this.call<{ answers: Answer[] }>('PUT', { form: this.version, read: valuesOf(this.answers), answers: sent, tried: this.tried })
        this.tried = []
        for (const f of ready) if (tidyValue(f, this.typed[f.id]) === sent[f.id]) this.drop(this.typed, f.id)
        this.merge(answers, sent)
        this.sending = {}
      } catch (e) {
        const code = e instanceof Problem ? e.code : 'internal'
        this.sending = {}
        this.error = e
        if (unsure.includes(code)) this.tried.push(sent)
        if (code === 'form_changed') {
          await this.renew()
          this.error = undefined
          this.formChanged = true
        }
        if (code === 'changed_by_someone_else') {
          await this.load().catch(() => {})
          // Either the person must choose now, or the visit itself is closed.
          if (Object.keys(this.theirs).length || !this.unsaved.length) this.error = undefined
        }
        return this.tell()
      }
    }
  }

  /** Reads the newest answers, and keeps what is typed. Says whether a colleague changed something. */
  async load(signal?: AbortSignal) {
    const { answers } = await this.call<{ answers: Answer[] }>('GET', undefined, signal)
    const news = this.merge(answers, {})
    this.loaded = true
    this.tell()
    return news
  }

  private merge(answers: Answer[], mine: Values) {
    const [before, now] = [valuesOf(this.answers), valuesOf(answers)]
    this.answers = answers
    let news = false
    for (const id of new Set([...Object.keys(before), ...Object.keys(now)])) {
      const value = now[id] ?? ''
      if (value === (before[id] ?? '') || value === mine[id] || this.tried.some((t) => t[id] === value)) continue
      news = true
      const field = this.fields.find((f) => f.id === id)
      if (field && id in this.typed && tidyValue(field, this.typed[id]) !== value) this.theirs[id] = value
    }
    return this.loaded && news
  }

  /** Before a visit is finished: saves everything, then looks for what colleagues answered. It fails if not all is saved, or if there is something new to look at. */
  async saveAll() {
    if (!this.asked.length && !this.answers.length && !this.unsaved.length) return
    for (const id of Object.keys(this.typed)) this.left.add(id)
    await this.save()
    if (this.unsaved.length) throw this.error ?? new Problem('invalid')
    if (await this.load()) throw new Problem('changed_by_someone_else')
  }

  private async call<T>(method: string, body?: unknown, closing?: AbortSignal): Promise<T> {
    try {
      return await call<T>(method, `/api/visits/${this.id}/answers`, body, closing ?? AbortSignal.timeout(40_000))
    } catch (e) {
      throw e instanceof Problem || closing?.aborted ? e : new Problem('offline')
    }
  }

  clear() {
    Object.assign(this, { answers: [], typed: {}, theirs: {}, tried: [], error: undefined, loaded: false })
    this.tell()
  }
}

const kept = new Map<string, VisitAnswers>()

export function answersOf(visit: string) {
  const found = kept.get(visit) ?? new VisitAnswers(visit)
  kept.set(visit, found)
  return found
}
/** Remembers them while their screen is open, and after that if something is not saved. */
export function keepAnswers(of: VisitAnswers) {
  kept.set(of.id, of)
  return () => {
    if (!of.unsaved.length) kept.delete(of.id)
  }
}
/** In one visit, or in any. */
export const hasUnsavedAnswers = (visit?: string) => [...kept.values()].some((a) => (!visit || a.id === visit) && a.unsaved.length > 0)

// Nothing stays for the next person.
whenPersonLeaves(() => {
  for (const answers of kept.values()) answers.clear()
  kept.clear()
})
