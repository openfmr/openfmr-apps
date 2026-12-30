// The steps of a visit. The vital signs are in vitals.ts.
import type { Role } from '../roles'
import { usualVitals, type Vital } from './vitals'

/** What the clinic wrote, by language. */
export type Names = Record<string, string>
export const partNames = ['vitals', 'notes', 'diagnoses', 'prescriptions'] as const
export type PartName = (typeof partNames)[number]
export type Step = {
  id: string
  /** Without one it is called like its parts. */
  names?: Names
  /** What is recorded in it. It is done when there is something in each. Several steps may have the same ones, but only one the vital signs. */
  parts: PartName[]
  /** Who normally does it. It gives and takes no right. */
  role?: Role
  /** No longer asked for. What was recorded is still shown. */
  hidden?: boolean
  /** The visit can't be finished before it is done, or skipped with a reason. */
  required?: boolean
  /** Steps that must be done or skipped first. */
  after?: string[]
  /** Not the clinic's: for what is recorded although no step has a place for it. */
  rest?: true
}
export type VisitType = { id: string; names?: Names; /** Can't be started any more. */ hidden?: boolean; steps: Step[] }
/** What a clinic sets up. A visit keeps the one that it started with. */
export type Workflow = { types: VisitType[] }
export type Setup = { steps: Step[]; vitals: Vital[] }

/** The usual one. It says only what differs from nothing, like the server. */
export const usualWorkflow: Workflow = { types: [{ id: 'visit', steps: partNames.map((part) => ({ id: part, parts: [part] })) }] }

export const defaultSetup: Setup = { steps: usualWorkflow.types[0]!.steps, vitals: usualVitals }

/** The words in this language, or else in another one that is there, the same as on the server. */
export const wordsIn = (names: Names | undefined, language: string) => names?.[language] ?? names?.en ?? Object.values(names ?? {})[0]

/** Every step in its order. Parts that no step has come last, and only show what is recorded. */
export const stepsOf = (steps: Step[]): Step[] => [
  ...steps,
  ...partNames.filter((p) => !steps.some((s) => s.parts.includes(p))).map((p) => ({ id: `other-${p}`, parts: [p], hidden: true, rest: true as const })),
]
