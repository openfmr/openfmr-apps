import { useText } from '@openfmr/kit'
import { EditFields } from '../forms/EditFields'
import { Preview } from '../forms/Preview'
import { fields as usualFields, nameFields } from '../patients/fields'
import { patientFields, type PatientFormSetup } from './patientForm'

/** The fields of the app and the clinic's own ones, next to a form that can be tried but not saved. */
export default function PatientFormEditor({ setup, onChange }: { setup: PatientFormSetup; onChange: (setup: PatientFormSetup) => void }) {
  const { t } = useText()
  const shown = patientFields(setup)
  // Those that are newer than the clinic's setup are offered too.
  const fields = shown.map((f) => setup.fields.find((s) => s.id === f.id) ?? { id: f.id, hidden: true })
  const lastName = (id: string) => nameFields.includes(id) && !fields.some((f) => f.id !== id && nameFields.includes(f.id) && !f.hidden)
  return (
    <>
      <EditFields title={t('setup.fields')} fields={fields} usualName={(id) => usualFields.find((f) => f.id === id)!.label} mayHide={(f) => !lastName(f.id)} onChange={(fields) => onChange({ fields })} />
      <p className="hint">{t('setup.namesStay')}</p>
      <Preview fields={shown} />
    </>
  )
}
