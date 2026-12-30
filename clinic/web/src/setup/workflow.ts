import { later } from '@openfmr/kit'
import { usualWorkflow, type Step, type Workflow } from '../visits/setup'
import type { Kind } from './setups'

const all: Step = { id: 'all', parts: ['vitals', 'notes', 'diagnoses', 'prescriptions'] }
const nurseThenDoctor: Step[] = [
  { id: 'measuring', parts: ['vitals'], role: 'nurse', required: true },
  { id: 'nurse', names: { en: 'Nurse’s note', ar: 'ملاحظة التمريض' }, parts: ['notes'], role: 'nurse' },
  { id: 'doctor', names: { en: 'Examination', ar: 'فحص الطبيب' }, parts: ['notes', 'diagnoses', 'prescriptions'], role: 'doctor', after: ['measuring'] },
]

export const workflow: Kind<Workflow> = {
  name: 'workflow',
  recordType: 'PlanDefinition',
  title: 'setup.workflow',
  usual: usualWorkflow,
  shared: { own: [] },
  starts: [
    { label: 'setup.start.usualVisit', setup: usualWorkflow },
    { label: 'setup.start.nurseDoctor', setup: { types: [{ id: 'visit', steps: nurseThenDoctor }] } },
    { label: 'setup.start.oneStep', setup: { types: [{ id: 'visit', steps: [all] }] } },
    {
      label: 'setup.start.twoTypes',
      setup: {
        types: [
          { id: 'first', names: { en: 'First visit', ar: 'زيارة أولى' }, steps: nurseThenDoctor },
          { id: 'follow-up', names: { en: 'Follow-up', ar: 'متابعة' }, steps: [all] },
        ],
      },
    },
  ],
  Editor: later(() => import('./WorkflowSetup')),
  summary: ({ types }, t) => t('setup.stepCount', { types: types.filter((v) => !v.hidden).length, steps: types.filter((v) => !v.hidden).flatMap((v) => v.steps.filter((s) => !s.hidden)).length }),
}
