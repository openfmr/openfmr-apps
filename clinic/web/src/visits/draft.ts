// What is typed into a visit, and whether the server has it.
//
// This lives outside the screen, in memory only, so that nothing typed is lost when someone
// opens another page before it is saved. It is never written to the browser's storage. The
// screen shows it again only after the server has let the current login open the visit.
import { call, Problem, whenPersonLeaves } from '@openfmr/kit'
import type { Label } from '../forms/fields'
import { answersOf, hasUnsavedAnswers } from '../forms/visitAnswers'
import type { Role } from '../roles'
import { defaultSetup, stepsOf, type Names, type PartName, type Setup, type Step, type VisitType } from './setup'
import { vitalIn } from './vitals'
import { checkVital } from './values'

export type Person = { id: string; name: string; birthDate?: string; gender?: string }
export type Kind = 'vital' | 'note' | 'diagnosis' | 'prescription'
export type Part = { id: string; version?: string; kind: Kind; text?: string; vital?: string; value?: string; lowerValue?: string; unit?: string; recorded?: string
  /** A value that another program recorded in a way that this screen can't edit, ready to be shown. */
  shown?: string
  unitMissing?: boolean
  /** Who saved a note or diagnosis last, if the login had a name. */
  by?: string
  /** Where a note or diagnosis was written, if that was recorded. */
  step?: string
}
export type VisitRecord = { id: string; version: string; patient: Person; started: string; ended?: string; finished: boolean; unclear?: boolean; parts: Part[]
  /** The kind of visit that it started as. Without one, the usual steps count. */
  workflow?: VisitType
  /** Why the usual steps are shown although the visit has its own. */
  workflowProblem?: string
  skipped?: Skipped[]
  /** What this person may not see. */
  refused?: (PartName | 'answers')[]
}
/** A step that was left out, and why. The names and the parts are there in case the visit's own steps can't be read. */
export type Skipped = { step: string; names?: Names; parts: PartName[]; reason: string; by?: string; role?: Role | string; at: string }
export type Typed = { text: string; value: string; lowerValue: string; unit: string }

export type Row = {
  id: string
  kind: Kind
  vital?: string
  /** The step on the screen that it belongs to, and never leaves. */
  step: string
  typed: Typed
  /** What the server has, as far as we know. */
  saved?: Part
  /** Sent, but the answer got lost, so it may have been saved. It is sent again unchanged first. */
  unsure?: Part
  /** What a colleague saved in the same place meanwhile. */
  theirs?: Part
  saving: boolean
  /** The user left the field, so a mistake may be shown. */
  left: boolean
  /** The unusual value that the user confirmed. */
  confirmed?: string
  error?: unknown
  /** Someone else marked it as a mistake while it was being changed here. */
  withdrawn?: boolean
  /** The user asked for this place, so it stays even while it is empty. */
  added?: boolean
  /** When it was last saved, so that an older answer can't undo it. */
  savedAt?: number
}

export const kindOf = { vitals: 'vital', notes: 'note', diagnoses: 'diagnosis', prescriptions: 'prescription' } as const satisfies Record<PartName, Kind>

/** The kind of record says which part of a visit it is. */
export const partOf = (kind: Kind) => (Object.keys(kindOf) as PartName[]).find((p) => kindOf[p] === kind)!

/**
 * A prescription that is being written. Unlike the rest it is never saved by itself: somebody must say
 * so, after seeing whether an allergy fits.
 */
export type Prescribing = {
  /** The same until it works, so that trying again never prescribes twice. */
  id: string
  medicine: string
  amount: string
  often: string
  longValue: string
  longUnit: 'd' | 'wk' | 'mo'
  note: string
  /** The ids of the allergies that fit, or "unread" if they can't be read, and why it is right anyway. */
  warned: string[]
  reason: string
  /** Sent, but the answer got lost, so it may have been saved. It is sent again unchanged first. */
  unsure?: object
}

export type State = 'empty' | 'saved' | 'saving' | 'unsaved'

const typedFrom = (p: Part): Typed => ({ text: p.text ?? '', value: p.value ?? '', lowerValue: p.lowerValue ?? '', unit: p.unit ?? '' })
const same = (a: Part, b: Part) => a.text === b.text && a.value === b.value && a.lowerValue === b.lowerValue && a.unit === b.unit && a.shown === b.shown
/** Prepares a text the way the server does, so that it comes back exactly as it was sent. */
const tidy = (text: string) => text.replace(/\p{Surrogate}/gu, '\ufffd').replace(/\r\n/g, '\n').replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '')
const tidyReason = (reason: string) => tidy(reason).replace(/\s+/g, ' ')
const blank = (row: Row) => !tidy(row.typed.text + row.typed.value + row.typed.lowerValue)

/** Nothing can be recorded any more. */
export const closed = (visit: VisitRecord) => visit.finished || !!visit.unclear

/** Whether the typed text is exactly what is saved. */
function unchanged(row: Row) {
  const typed = row.saved && typedFrom(row.saved)
  return !!typed && (Object.keys(typed) as (keyof Typed)[]).every((k) => typed[k] === row.typed[k])
}

export type Content = { part: Part; unusual?: string } | { mistake: string }

/** What would be saved, or the key of the text that says why it can't be. */
export function contentOf(row: Row, setup: Setup): Content {
  const base = { id: row.id, kind: row.kind, version: row.saved?.version }
  if (blank(row)) return { mistake: 'visits.cannotRemove' }
  if (row.kind !== 'vital') return { part: { ...base, text: tidy(row.typed.text), step: row.step } }
  const checked = checkVital(vitalIn(setup.vitals, row.vital!), row.typed)
  if ('mistake' in checked) return checked
  const { value, lowerValue } = checked
  const shown = lowerValue === undefined ? value : `${value} / ${lowerValue}`
  return {
    part: { ...base, vital: row.vital, value, lowerValue, unit: row.typed.unit },
    unusual: checked.unusual && row.confirmed !== `${shown} ${row.typed.unit}` ? shown : undefined,
  }
}

export function stateOf(row: Row, setup: Setup): State {
  if (row.saving) return 'saving'
  if (row.unsure || row.theirs || row.withdrawn) return 'unsaved'
  if (row.saved) {
    if (unchanged(row)) return 'saved'
    const content = contentOf(row, setup)
    return 'part' in content && same(content.part, row.saved) ? 'saved' : 'unsaved'
  }
  return blank(row) ? 'empty' : 'unsaved'
}

export class Draft {
  visit?: VisitRecord
  rows: Row[] = []
  /** Something here was typed before the page was left. */
  returned = false
  /** What colleagues added, changed or withdrew since the user last asked to finish. */
  news: Row[] = []
  /** Steps that colleagues skipped since then. */
  newSkips: Skipped[] = []
  /** Why a step is being skipped, by its id, while that is typed. */
  reasons = new Map<string, string>()
  /** What is being prescribed, by step. */
  prescribing = new Map<string, Prescribing>()
  /** The ids of what was prescribed or stopped here, which is no news. */
  prescribed = new Set<string>()
  private sentReasons: { step: string; reason: string }[] = []
  private listeners = new Set<() => void>()
  private count = 0
  private saves = 0
  private running = new Map<string, Promise<void>>()

  constructor(readonly id: string, public setup: Setup) {}

  stateOf = (row: Row) => stateOf(row, this.setup)

  /** The steps that the visit started with, and a place for what is recorded outside of them. */
  get steps() {
    return stepsOf(this.visit?.workflow?.steps ?? this.setup.steps)
  }

  rowsOf = (step: Step, part: PartName) => this.rows.filter((r) => r.kind === kindOf[part] && r.step === step.id)

  /**
   * The step that something recorded belongs to: the one it was written in. If nobody recorded that,
   * or the visit has no such step, it is the first one that people see with this kind of record.
   * The server does the same, in `place`.
   */
  private place(part: Part) {
    const possible = this.steps.filter((s) => s.parts.some((p) => kindOf[p] === part.kind))
    return (possible.find((s) => s.id === part.step) ?? possible.find((s) => !s.hidden) ?? possible[0]!).id
  }

  /** Whether another step that people see has this too, so that its name alone doesn't say which one is meant. */
  shared = (part: PartName) => this.steps.filter((s) => !s.hidden && s.parts.includes(part)).length > 1

  skipsOf = (step: Step) => this.visit?.skipped?.filter((s) => s.step === step.id) ?? []

  /** The clinic can have hidden all vital signs. Then they keep no step waiting. */
  get asksVitals() {
    return this.setup.vitals.some((v) => !v.hidden)
  }

  /** The parts of a step in which nothing is saved yet, and the keys of the vital signs that the clinic requires in it. */
  private lacking(step: Step) {
    const saved = (p: PartName) => this.rowsOf(step, p).filter((r) => r.saved)
    return {
      // Most visits need no medicine, so prescriptions keep a step waiting only if there is nothing else in it.
      parts: step.parts.filter((p) => !saved(p).length && (p !== 'vitals' || this.asksVitals) && (p !== 'prescriptions' || step.parts.length === 1)),
      vitals: step.parts.includes('vitals') ? this.setup.vitals.filter((v) => v.required && !v.hidden && !saved('vitals').some((r) => r.vital === v.id)).map((v) => v.label) : [],
    }
  }

  mayNotSee = (part: PartName) => !!this.visit?.refused?.includes(part)

  isDone = (step: Step) => {
    const { parts, vitals } = this.lacking(step)
    return this.skipsOf(step).length > 0 || !(parts.length || vitals.length)
  }

  /** The steps that must be done before this one begins. */
  waitsFor = (step: Step) => this.steps.filter((s) => !s.hidden && step.after?.includes(s.id) && !this.isDone(s))

  /** Whether something depends on this step: the end of the visit, or another step. */
  matters = (step: Step) => !step.hidden && !step.parts.some(this.mayNotSee) && (!!step.required || this.lacking(step).vitals.length > 0 || this.steps.some((s) => !s.hidden && s.after?.includes(step.id)))

  /** What this clinic requires and is neither saved nor skipped: whole steps, parts of a step, the keys of the texts of vital signs, or its own questions. */
  get missing(): ({ step: Step; part?: PartName } | { question: Label } | string)[] {
    const steps = this.steps.filter((s) => !s.hidden && !this.skipsOf(s).length).flatMap((step) => {
      const { parts, vitals } = this.lacking(step)
      const whole = parts.length === step.parts.length
      return [...(!step.required ? [] : whole ? [{ step }] : parts.map((part) => ({ step, part }))), ...vitals]
    })
    return [...steps, ...answersOf(this.id).missing.map((question) => ({ question }))]
  }

  /** Takes over what the clinic changed while the visit was open. */
  use(setup: Setup) {
    if (setup === this.setup) return
    this.setup = setup
    this.fill()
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

  get unsaved() {
    return this.rows.filter((r) => ['unsaved', 'saving'].includes(this.stateOf(r)))
  }

  /** Reasons that are typed, but not saved. */
  get unsavedReasons() {
    return [...this.reasons].filter(([, reason]) => tidyReason(reason)).map(([step, reason]) => ({ step, reason }))
  }

  get anythingUnsaved() {
    return this.unsaved.length > 0 || this.unsavedReasons.length > 0 || this.unsavedPrescriptions.length > 0
  }

  /** What is typed as a prescription, but not prescribed. */
  get unsavedPrescriptions() {
    return [...this.prescribing].filter(([, p]) => p.unsure || tidy(p.medicine + p.amount + p.often + p.longValue + p.note)).map(([step, p]) => ({ step, ...p }))
  }

  /** Without one, nothing is being prescribed in this step any more. */
  setPrescribing(step: string, p?: Prescribing) {
    if (p) this.prescribing.set(step, p)
    else this.prescribing.delete(step)
    this.tell()
  }

  /** Without a reason, the step is not being skipped any more. */
  setReason(step: string, reason?: string) {
    if (reason === undefined) this.reasons.delete(step)
    else this.reasons.set(step, reason)
    this.tell()
  }

  private newRow(step: string, kind: Kind, vital?: string): Row {
    const unit = vital ? vitalIn(this.setup.vitals, vital).defaultUnit : ''
    return { id: crypto.randomUUID(), step, kind, vital, typed: { text: '', value: '', lowerValue: '', unit }, saving: false, left: false }
  }

  add(step: Step, part: PartName) {
    this.rows.push({ ...this.newRow(step.id, kindOf[part]), added: true })
    this.tell()
  }

  clear() {
    this.rows = []
    this.news = []
    this.newSkips = []
    this.reasons.clear()
    this.prescribing.clear()
    this.prescribed.clear()
    this.sentReasons = []
    this.visit = undefined
    this.returned = false
    this.tell()
  }

  type(row: Row, change: Partial<Typed>) {
    row.typed = { ...row.typed, ...change }
    row.left = false
    if (!row.unsure) row.error = undefined
    this.tell()
  }

  discard(row: Row) {
    if (row.saved) Object.assign(row, { typed: typedFrom(row.saved), unsure: undefined, theirs: undefined, error: undefined, left: false })
    else this.rows = this.rows.filter((r) => r !== row)
    this.fill()
    this.tell()
  }

  confirm(row: Row) {
    const content = contentOf(row, this.setup)
    if ('part' in content && content.unusual) row.confirmed = `${content.unusual} ${row.typed.unit}`
    return this.save(row)
  }

  keepMine(row: Row) {
    row.saved = row.theirs
    row.theirs = undefined
    return this.save(row)
  }

  keepTheirs(row: Row) {
    row.saved = row.theirs
    this.discard(row)
  }

  /** Saves what is typed as something new, after a colleague withdrew the old one. */
  saveAsNew(row: Row) {
    row.withdrawn = false
    return this.save(row)
  }

  /** Saves a row if it needs it. While it is being saved, later changes wait for their turn. */
  save(row: Row): Promise<void> {
    row.left = true
    let running = this.running.get(row.id)
    if (!running) {
      running = this.saveNow(row).finally(() => this.running.delete(row.id))
      this.running.set(row.id, running)
    }
    return running
  }

  private async saveNow(row: Row): Promise<void> {
    if (row.theirs || row.withdrawn || (this.visit && closed(this.visit)) || this.stateOf(row) !== 'unsaved') return this.tell()
    const content = contentOf(row, this.setup)
    let body = row.unsure
    if (!body) {
      if ('mistake' in content || content.unusual) return this.tell()
      body = content.part
      if (this.steps.some((s) => s.rest && s.id === row.step)) body = { ...body, step: undefined }
    }
    const sent = row.typed
    row.saving = true
    row.error = undefined
    this.tell()
    let again = false
    try {
      row.saved = await send<Part>('PUT', `/api/visits/${this.id}/parts/${row.id}`, body)
      row.savedAt = ++this.saves
      const now = contentOf(row, this.setup)
      if ('part' in now && same(now.part, body)) {
        // Someone in the middle of "6.5" may have come to "6.", which means the same as 6: leave it.
        if (row.typed === sent) row.typed = typedFrom(row.saved)
      } else again = row.left // what was typed meanwhile is saved now, if the user has left the field
      row.unsure = undefined
      row.saving = false
      this.fill() // the next step may begin now
    } catch (e) {
      row.saving = false
      row.error = e
      const code = e instanceof Problem ? e.code : ''
      if (code !== 'login_needed') row.unsure = ['offline', 'engine_unreachable', 'internal', ''].includes(code) ? body : undefined
      if (code === 'changed_by_someone_else' || (code === 'not_found' && row.saved)) await this.load().catch(() => {})
    }
    this.tell()
    if (again) return this.saveNow(row)
  }

  async saveAll() {
    await Promise.all(this.rows.map((r) => (this.stateOf(r) === 'empty' ? undefined : this.save(r))))
  }

  /** Reads the newest version of the visit, and keeps everything that is typed but not saved. */
  async load(signal?: AbortSignal) {
    const asked = this.saves
    this.merge(await call<VisitRecord>('GET', `/api/visits/${this.id}`, undefined, signal), asked)
  }

  /** Repeating this is harmless: the server answers the same when the visit is finished already. */
  async finish() {
    if (!this.visit || closed(this.visit) || this.anythingUnsaved || this.missing.length) return
    try {
      this.merge(await send<VisitRecord>('POST', `/api/visits/${this.id}/finish`, { version: this.visit.version }))
    } catch (e) {
      if (!(e instanceof Problem && e.code === 'changed_by_someone_else')) throw e
      await this.load()
      if (!this.visit.finished) throw e
    }
  }

  /** Leaves a step out, for the reason that is typed. The server keeps it, and who gave it when. */
  async skip(step: Step) {
    const reason = tidyReason(this.reasons.get(step.id) ?? '')
    if (!reason) return
    await this.load() // a colleague may have done it meanwhile, or the last answer got lost
    if (!this.visit || closed(this.visit)) return // the reason stays, to be read
    if (!this.isDone(step)) {
      this.sentReasons.push({ step: step.id, reason })
      this.merge(await send<VisitRecord>('POST', `/api/visits/${this.id}/skip`, { step: step.id, reason, version: this.visit.version }))
    }
    this.setReason(step.id)
  }

  private merge(visit: VisitRecord, asked = this.saves) {
    const first = !this.visit
    for (const skip of visit.skipped ?? []) {
      // One's own is no news, also if its answer got lost.
      if (this.sentReasons.some((o) => o.step === skip.step && o.reason === skip.reason)) {
        if (tidyReason(this.reasons.get(skip.step) ?? '') === skip.reason) this.reasons.delete(skip.step)
      } else if (!first && !this.visit!.skipped?.some((o) => o.step === skip.step && o.at === skip.at)) this.newSkips.push(skip)
    }
    this.visit = visit
    const newer = (row: Row) => row.saving || (row.savedAt ?? 0) > asked // what we know is newer, or about to be
    const news = (row: Row) => {
      if (!first && !this.news.includes(row) && !this.prescribed.has(row.id)) this.news.push(row)
    }
    for (const part of visit.parts) {
      const row = this.rows.find((r) => r.id === part.id)
      if (!row) {
        const added = { ...this.newRow(this.place(part), part.kind, part.vital), id: part.id, typed: typedFrom(part), saved: part }
        this.rows.push(added)
        news(added)
      } else if (newer(row)) {
        continue
      } else if (row.unsure && same(part, row.unsure)) {
        Object.assign(row, { saved: part, unsure: undefined, error: undefined }) // it had arrived after all
      } else if (this.stateOf(row) === 'saved') {
        if (part.version !== row.saved?.version) news(row)
        Object.assign(row, { saved: part, typed: typedFrom(part), error: undefined })
      } else if (part.version !== row.saved?.version) {
        Object.assign(row, { theirs: part, unsure: undefined, error: undefined })
      }
    }
    for (const row of [...this.rows]) {
      if (!row.saved || newer(row) || visit.parts.some((p) => p.id === row.id)) continue
      news(row)
      if (this.stateOf(row) === 'saved') this.rows = this.rows.filter((r) => r !== row)
      // Its place in the engine is taken, so what is typed here needs a new one.
      else Object.assign(row, { id: crypto.randomUUID(), saved: undefined, unsure: undefined, theirs: undefined, error: undefined, withdrawn: true })
    }
    this.fill()
    this.tell()
  }

  /** Offers a place for each thing that the setup asks for, but no empty one next to a filled one. */
  private fill() {
    const empty = (r: Row) => this.stateOf(r) === 'empty'
    const alike = (step: string, kind: Kind, vital?: string) => (r: Row) => r.step === step && r.kind === kind && r.vital === vital && !r.saved?.shown
    this.rows = this.rows.filter((r) => !empty(r) || r.added || !this.rows.some((o) => !empty(o) && alike(r.step, r.kind, r.vital)(o)))
    const offer = (step: string, kind: Kind, vital?: string) => {
      if (!this.rows.some(alike(step, kind, vital))) this.rows.push(this.newRow(step, kind, vital))
    }
    for (const step of this.steps) {
      if (step.hidden || this.waitsFor(step).length) continue
      for (const part of step.parts) {
        if (part === 'prescriptions') continue // they have a form of their own
        if (part !== 'vitals') offer(step.id, kindOf[part])
        else for (const v of this.setup.vitals) if (!v.hidden) offer(step.id, 'vital', v.id)
      }
    }
    const order = this.setup.vitals.map((v) => v.id)
    const place = (r: Row) => (r.vital && order.includes(r.vital) ? order.indexOf(r.vital) : order.length)
    this.rows.sort((a, b) => place(a) - place(b))
  }
}

/** A connection that hangs must not look like saving for ever. */
export async function send<T>(method: string, address: string, body: unknown): Promise<T> {
  try {
    return await call<T>(method, address, body, AbortSignal.timeout(40_000))
  } catch (e) {
    throw e instanceof Problem ? e : new Problem('offline')
  }
}

const drafts = new Map<string, Draft>()

export function openDraft(id: string, setup: Setup = defaultSetup) {
  const draft = drafts.get(id) ?? new Draft(id, setup)
  draft.setup = setup
  draft.returned = draft.anythingUnsaved
  return draft
}

/** Remembers a draft while its screen is open, and after that if something in it is unsaved. */
export function keepDraft(draft: Draft) {
  drafts.set(draft.id, draft)
  return () => {
    if (!draft.anythingUnsaved) drafts.delete(draft.id)
  }
}

// Nothing stays for the next person, also if their screen has already got hold of a draft.
whenPersonLeaves(() => {
  for (const draft of drafts.values()) draft.clear()
  drafts.clear()
})

export const hasUnsaved = (id: string) => !!drafts.get(id)?.anythingUnsaved || hasUnsavedAnswers(id)

export const hasUnsavedVisits = () => [...drafts.values()].some((d) => d.anythingUnsaved) || hasUnsavedAnswers()

addEventListener('beforeunload', (e) => {
  if (hasUnsavedVisits()) e.preventDefault()
})
