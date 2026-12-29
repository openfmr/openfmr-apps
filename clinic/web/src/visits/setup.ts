// What the visit screen asks for, and in which order. A clinic can replace this without
// touching the screens. It may hide, reorder and require things, and choose what counts as
// unusual. What is impossible is decided by the server, whatever is written here.
import type { Role } from '../roles'
import table from '../../../internal/visits/vitals.json' with { type: 'json' }

export type Limits = { min: number; max: number }
export type Unit = {
  /** A UCUM code. The server refuses units that it does not know for this vital sign. */
  code: string
  label: string
  /** Values outside these are refused. They differ by unit, so they belong to it. */
  impossible: Limits
  /** Values outside these are questioned, and saved if the user says that they are right. */
  unusual: Limits
  /** For the lower of two values. */
  lower?: { impossible: Limits; unusual: Limits }
}
export type Vital = {
  /** One that the server knows, such as "temperature". */
  id: string
  /** The key of a text. A clinic can also write its own words here: they are shown as they are. */
  label: string
  units: Unit[]
  defaultUnit: string
  /** No longer asked for. What was recorded is still shown. */
  hidden: boolean
  /** The visit can't be finished without it. */
  required: boolean
}
/** What the clinic wrote, by language. */
export type Names = Record<string, string>
export const partNames = ['vitals', 'notes', 'diagnoses'] as const
export type PartName = (typeof partNames)[number]
export type Step = {
  id: string
  /** Without one it is called like its parts. */
  names?: Names
  /** What is recorded in it. It is done when there is something in each. */
  parts: PartName[]
  /** Who normally does it. It gives and takes no right. */
  role?: Role
  /** No longer asked for. What was recorded is still shown. */
  hidden?: boolean
  /** The visit can't be finished before it is done, or skipped with a reason. */
  required?: boolean
  /** Steps that must be done or skipped first. */
  after?: string[]
}
export type VisitType = { id: string; names?: Names; /** Can't be started any more. */ hidden?: boolean; steps: Step[] }
/** What a clinic sets up. A visit keeps the one that it started with. */
export type Workflow = { types: VisitType[] }
export type Setup = { steps: Step[]; vitals: Vital[] }

/** The usual one. It says only what differs from nothing, like the server. */
export const usualWorkflow: Workflow = { types: [{ id: 'visit', steps: partNames.map((part) => ({ id: part, parts: [part] })) }] }

type Served = { text: string; possible: number[]; lowerPossible?: number[] }
const limits = ([min, max]: number[]): Limits => ({ min: min!, max: max! })

function vital(id: keyof typeof table, unusual: Record<string, Limits>, lowerUnusual?: Limits): Vital {
  const units = Object.entries(table[id].units as unknown as Record<string, Served>).map(([code, unit]) => ({
    code,
    label: unit.text,
    impossible: limits(unit.possible),
    unusual: unusual[code]!,
    lower: unit.lowerPossible && lowerUnusual && { impossible: limits(unit.lowerPossible), unusual: lowerUnusual },
  }))
  return { id, label: `visits.vital.${id}`, units, defaultUnit: units[0]!.code, hidden: false, required: false }
}

// These catch slips of the finger and are not medical advice. They suit adults: common values of
// newborns and small children are questioned too, such as a blood pressure of 65 / 35.
export const defaultSetup: Setup = {
  steps: usualWorkflow.types[0]!.steps,
  vitals: [
    vital('temperature', { Cel: { min: 35, max: 40.5 }, '[degF]': { min: 95, max: 105 } }),
    vital('pulse', { '/min': { min: 40, max: 200 } }),
    vital('breathing', { '/min': { min: 8, max: 60 } }),
    vital('oxygen', { '%': { min: 90, max: 100 } }),
    vital('bloodPressure', { 'mm[Hg]': { min: 80, max: 200 } }, { min: 40, max: 120 }),
    vital('weight', { kg: { min: 2, max: 250 }, '[lb_av]': { min: 4, max: 550 } }),
    vital('height', { cm: { min: 40, max: 210 }, '[in_i]': { min: 16, max: 83 } }),
  ],
}

/** How to show a vital sign, also one that was recorded before the clinic took it out. */
export const vitalIn = (setup: Setup, id: string): Vital =>
  setup.vitals.find((v) => v.id === id) ?? defaultSetup.vitals.find((v) => v.id === id)!

/** The units to choose from, and the one that is in use even if the clinic took it out. */
export function unitsOf(vital: Vital, inUse: string): Unit[] {
  if (vital.units.some((u) => u.code === inUse)) return vital.units
  const old = defaultSetup.vitals.find((v) => v.id === vital.id)?.units.find((u) => u.code === inUse)
  return old ? [...vital.units, old] : vital.units
}

/** The words in this language, or else in another one that is there. */
export const wordsIn = (names: Names | undefined, language: string) => names?.[language] ?? Object.values(names ?? {})[0]

/** Every step in its order. Parts that no step has come last, and only show what is recorded. */
export const stepsOf = (steps: Step[]): Step[] => [
  ...steps,
  ...partNames.filter((p) => !steps.some((s) => s.parts.includes(p))).map((p) => ({ id: `other-${p}`, parts: [p], hidden: true })),
]
