// What is typed into a visit, and whether the server has it.
//
// This lives outside the screen, in memory only, so that nothing typed is lost when someone
// opens another page before it is saved. It is never written to the browser's storage. The
// screen shows it again only after the server has let the current login open the visit.
import { call, Problem } from '@openfmr/kit'
import { defaultSetup, vitalIn, type Setup, type Step } from './setup'
import { checkVital } from './values'

export type Person = { id: string; name: string; birthDate?: string; gender?: string }
export type Kind = 'vital' | 'note' | 'diagnosis'
export type Part = { id: string; version?: string; kind: Kind; text?: string; vital?: string; value?: string; lowerValue?: string; unit?: string }
export type VisitRecord = { id: string; version: string; patient: Person; started: string; ended?: string; finished: boolean; parts: Part[] }
export type Typed = { text: string; value: string; lowerValue: string; unit: string }

export type Row = {
  id: string
  kind: Kind
  vital?: string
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
  /** The user asked for this place, so it stays even while it is empty. */
  added?: boolean
  /** When it was last saved, so that an older answer can't undo it. */
  savedAt?: number
}

export const kindOf = { vitals: 'vital', notes: 'note', diagnoses: 'diagnosis' } as const satisfies Record<Step['id'], Kind>

export type State = 'empty' | 'saved' | 'saving' | 'unsaved'

const typedFrom = (p: Part): Typed => ({ text: p.text ?? '', value: p.value ?? '', lowerValue: p.lowerValue ?? '', unit: p.unit ?? '' })
const same = (a: Part, b: Part) => a.text === b.text && a.value === b.value && a.lowerValue === b.lowerValue && a.unit === b.unit
const blank = (row: Row) => !(row.typed.text + row.typed.value + row.typed.lowerValue).trim()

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
  if (row.kind !== 'vital') return { part: { ...base, text: row.typed.text.replace(/\r\n/g, '\n').trim() } }
  const checked = checkVital(vitalIn(setup, row.vital!), row.typed)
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
  if (row.unsure || row.theirs) return 'unsaved'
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
  private listeners = new Set<() => void>()
  private count = 0
  private saves = 0
  private running = new Map<string, Promise<void>>()

  constructor(readonly id: string, public setup: Setup) {}

  stateOf = (row: Row) => stateOf(row, this.setup)

  /** What this clinic requires and is not saved yet, as keys of texts. */
  get missing() {
    const nothing = (f: (r: Row) => boolean) => !this.rows.some((r) => f(r) && r.saved)
    return this.setup.steps.filter((s) => !s.hidden).flatMap((step) => [
      ...(step.required && nothing((r) => r.kind === kindOf[step.id]) ? [`visits.${step.id}`] : []),
      ...(step.id === 'vitals' ? this.setup.vitals.filter((v) => v.required && !v.hidden && nothing((r) => r.vital === v.id)).map((v) => v.label) : []),
    ])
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

  private newRow(kind: Kind, vital?: string): Row {
    const unit = vital ? vitalIn(this.setup, vital).defaultUnit : ''
    return { id: crypto.randomUUID(), kind, vital, typed: { text: '', value: '', lowerValue: '', unit }, saving: false, left: false }
  }

  add(kind: Kind) {
    this.rows.push({ ...this.newRow(kind), added: true })
    this.tell()
  }

  clear() {
    this.rows = []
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
    if (row.theirs || this.visit?.finished || this.stateOf(row) !== 'unsaved') return this.tell()
    const content = contentOf(row, this.setup)
    let body = row.unsure
    if (!body) {
      if ('mistake' in content || content.unusual) return this.tell()
      body = content.part
    }
    row.saving = true
    row.error = undefined
    this.tell()
    let again = false
    try {
      row.saved = await send<Part>('PUT', `/api/visits/${this.id}/parts/${row.id}`, body)
      row.savedAt = ++this.saves
      again = row.left // what was typed meanwhile is saved now, if the user has left the field
      row.unsure = undefined
      row.saving = false
    } catch (e) {
      row.saving = false
      row.error = e
      const code = e instanceof Problem ? e.code : ''
      if (code !== 'login_needed') row.unsure = ['offline', 'engine_unreachable', 'internal', ''].includes(code) ? body : undefined
      if (code === 'changed_by_someone_else') await this.load().catch(() => {})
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
    if (!this.visit || this.unsaved.length || this.missing.length) return
    try {
      this.merge(await send<VisitRecord>('POST', `/api/visits/${this.id}/finish`, { version: this.visit.version }))
    } catch (e) {
      if (!(e instanceof Problem && e.code === 'changed_by_someone_else')) throw e
      await this.load()
      if (!this.visit.finished) throw e
    }
  }

  private merge(visit: VisitRecord, asked = this.saves) {
    this.visit = visit
    for (const part of visit.parts) {
      const row = this.rows.find((r) => r.id === part.id)
      if (!row) {
        this.rows.push({ ...this.newRow(part.kind, part.vital), id: part.id, typed: typedFrom(part), saved: part })
      } else if (row.saving || (row.savedAt ?? 0) > asked) {
        // What we know about it is newer, or about to be.
      } else if (row.unsure && same(part, row.unsure)) {
        Object.assign(row, { saved: part, unsure: undefined, error: undefined }) // it had arrived after all
      } else if (this.stateOf(row) === 'saved') {
        Object.assign(row, { saved: part, typed: typedFrom(part), error: undefined })
      } else if (part.version !== row.saved?.version) {
        Object.assign(row, { theirs: part, unsure: undefined, error: undefined })
      }
    }
    this.fill()
    this.tell()
  }

  /** Offers a place for each thing that the setup asks for, but no empty one next to a filled one. */
  private fill() {
    const empty = (r: Row) => this.stateOf(r) === 'empty'
    const alike = (kind: Kind, vital?: string) => (r: Row) => r.kind === kind && r.vital === vital
    this.rows = this.rows.filter((r) => !empty(r) || r.added || !this.rows.some((o) => !empty(o) && alike(r.kind, r.vital)(o)))
    const offer = (kind: Kind, vital?: string) => {
      if (!this.rows.some(alike(kind, vital))) this.rows.push(this.newRow(kind, vital))
    }
    for (const step of this.setup.steps) {
      if (step.hidden) continue
      if (step.id !== 'vitals') offer(kindOf[step.id])
      else for (const v of this.setup.vitals) if (!v.hidden) offer('vital', v.id)
    }
    const order = this.setup.vitals.map((v) => v.id)
    const place = (r: Row) => (r.vital && order.includes(r.vital) ? order.indexOf(r.vital) : order.length)
    this.rows.sort((a, b) => place(a) - place(b))
  }
}

/** A connection that hangs must not look like saving for ever. */
async function send<T>(method: string, address: string, body: unknown): Promise<T> {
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
  draft.returned = draft.unsaved.length > 0
  return draft
}

/**
 * Remembers a draft while its screen is open, and after that if the user went to another page
 * with something unsaved.
 */
export function keepDraft(draft: Draft) {
  drafts.set(draft.id, draft)
  return () => {
    if (!leftPage(`/visits/${draft.id}`)) dropDrafts()
    else if (!draft.unsaved.length) drafts.delete(draft.id)
  }
}

/** When a screen closes at the same address, someone logged out, or another person logged in. */
export const leftPage = (address: string) => location.pathname !== address

/** Nothing stays for the next person, also if their screen has already got hold of a draft. */
export function dropDrafts() {
  for (const draft of drafts.values()) draft.clear()
  drafts.clear()
}

export const hasUnsaved = (id: string) => !!drafts.get(id)?.unsaved.length

addEventListener('beforeunload', (e) => {
  if ([...drafts.values()].some((d) => d.unsaved.length)) e.preventDefault()
})
