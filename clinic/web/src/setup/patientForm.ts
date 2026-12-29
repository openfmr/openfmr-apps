import { later } from '@openfmr/kit'
import { usualPatientForm, type Kind, type PatientFormSetup } from './setups'

export const patientForm: Kind<PatientFormSetup> = {
  name: 'patient-form',
  recordType: 'Questionnaire',
  title: 'setup.patientForm',
  usual: usualPatientForm,
  starts: [
    { label: 'setup.start.usual', setup: usualPatientForm },
    { label: 'setup.start.short', setup: { fields: [{ id: 'givenName' }, { id: 'familyName' }, { id: 'phone' }, { id: 'birthDate', hidden: true }, { id: 'gender', hidden: true }, { id: 'address', hidden: true }] } },
  ],
  Editor: later(() => import('./PatientFormSetup')),
  summary: (setup, t) => t('setup.fieldCount', { count: setup.fields.filter((f) => !f.hidden).length }),
}
