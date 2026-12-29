// What the visit screen asks for, and in which order. A clinic can replace this without
// touching the screens. It may hide, reorder and require things, and choose what counts as
// unusual. What is impossible is decided by the server, whatever is written here.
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
export type Step = { id: 'vitals' | 'notes' | 'diagnoses'; /** Like the label of a vital sign. */ label?: string; hidden: boolean; required: boolean }
export type Setup = { steps: Step[]; vitals: Vital[] }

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
  steps: [
    { id: 'vitals', hidden: false, required: false },
    { id: 'notes', hidden: false, required: false },
    { id: 'diagnoses', hidden: false, required: false },
  ],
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

export const stepLabel = (step: Step) => step.label ?? `visits.${step.id}`

/** Every step in its order. Those that the clinic left out come last, and only show what is recorded. */
export const stepsOf = (setup: Setup): Step[] => [
  ...setup.steps,
  ...defaultSetup.steps.filter((d) => !setup.steps.some((s) => s.id === d.id)).map((d) => ({ ...d, hidden: true, required: false })),
]
