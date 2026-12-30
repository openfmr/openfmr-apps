import { call } from '@openfmr/kit'
import type { ComponentType } from 'react'
import type { Role } from '../roles'

// What a clinic set up, as the server keeps it. It says only what differs from the usual, so
// that a newer version of the app can still work with it.

/** Without `setup`, the usual one counts. */
export type Saved<S> = { setup?: S; version?: string; saved?: string; problem?: 'broken' | 'not_allowed' | 'unreachable' }

/** One thing that a clinic can set up. EditSetup does the rest: drafts, switching on, two people at once, earlier versions. */
export type Kind<S> = {
  /** Its name for the server, in a file of clinic/internal/setup. Its screen is at /setup/<name>. */
  name: string
  /** What it is saved as, which decides who may change it. */
  recordType: 'Questionnaire' | 'PlanDefinition' | 'Basic'
  /** Keys of texts. */
  title: string
  /** What counts while the clinic has none of its own. */
  usual: S
  /** Whether it can be a file, or come from the marketplace. `own` belongs to this clinic alone: it is never in a file, and stays. */
  shared?: { own: (keyof S & string)[] }
  /** To start from. They must fit any country. */
  starts: { label: string; setup: S }[]
  /** Changes the setup on the screen, and shows what will come of it. Use later() of the kit, because only administrators need it. */
  Editor: ComponentType<{ setup: S; onChange: (setup: S) => void }>
  /** For whom switching it on changed something, if that is not everybody. `mine` is the role of the person who did it. */
  effect?: (before: S, after: S, t: (key: string, values?: Record<string, string | number>) => string, mine: Role) => string
  /** A few words that tell earlier versions apart. */
  summary: (setup: S, t: (key: string, values?: Record<string, string | number>) => string) => string
}

export type Both<S> = { current: Saved<S>; draft: Saved<S> }

/** By name. What is not in there, the server doesn't know. */
export type InUse = Record<string, Saved<unknown> | undefined>

/** Whether two setups say the same, whatever the order of their parts is. */
export const sameSetup = (a: unknown, b: unknown) => JSON.stringify(a, sorted) === JSON.stringify(b, sorted)
const sorted = (_: string, value: unknown) =>
  value && typeof value === 'object' && !Array.isArray(value) ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => (a < b ? -1 : 1))) : value

/** Whether a draft was saved that says something else than what is in use. */
export const draftWaits = <S>({ usual }: Kind<S>, { current, draft }: Both<S>) => !!draft.setup && (!!current.problem || !sameSetup(draft.setup, current.setup ?? usual))

export const loadSetups = (signal?: AbortSignal) => call<InUse>('GET', '/api/setup', undefined, signal)
