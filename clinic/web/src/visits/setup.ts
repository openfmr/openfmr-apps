// The steps of a visit. The vital signs are in vitals.ts.
import { usualVitals, type Vital } from './vitals'

export type Step = { id: 'vitals' | 'notes' | 'diagnoses'; /** Like the label of a vital sign. */ label?: string; hidden: boolean; required: boolean }
export type Setup = { steps: Step[]; vitals: Vital[] }

export const defaultSetup: Setup = {
  steps: [
    { id: 'vitals', hidden: false, required: false },
    { id: 'notes', hidden: false, required: false },
    { id: 'diagnoses', hidden: false, required: false },
  ],
  vitals: usualVitals,
}

export const stepLabel = (step: Step) => step.label ?? `visits.${step.id}`

/** Every step in its order. Those that the clinic left out come last, and only show what is recorded. */
export const stepsOf = (setup: Setup): Step[] => [
  ...setup.steps,
  ...defaultSetup.steps.filter((d) => !setup.steps.some((s) => s.id === d.id)).map((d) => ({ ...d, hidden: true, required: false })),
]
