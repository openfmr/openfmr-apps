import { Button, Panel, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { nameFields } from '../patients/fields'
import { OneField } from '../patients/OneField'
import { patientFields, usualPatientForm, type Kind, type PatientFormSetup } from './setups'

/** Order, show and require the fields, next to a form that can be tried but not saved. */
function PatientFormEditor({ setup, onChange }: { setup: PatientFormSetup; onChange: (setup: PatientFormSetup) => void }) {
  const { t } = useText()
  const fields = patientFields(setup)
  const [tried, setTried] = useState<Record<string, string>>({})
  const [moved, setMoved] = useState('')
  const table = useRef<HTMLTableElement>(null)

  const focusNext = useRef('')
  useEffect(() => {
    if (focusNext.current) table.current?.querySelector<HTMLElement>(`[data-move="${focusNext.current}"]`)?.focus()
    focusNext.current = ''
  }, [setup])

  const save = (next: typeof fields) => onChange({ fields: next.map(({ id, hidden, required }) => ({ id, ...(hidden && { hidden }), ...(required && { required }) })) })
  const set = (id: string, change: { hidden?: boolean; required?: boolean }) => save(fields.map((f) => (f.id === id ? { ...f, ...change } : f)))
  function move(from: number, to: number) {
    const next = [...fields]
    next.splice(to, 0, ...next.splice(from, 1))
    save(next)
    setMoved(t('setup.moved', { field: t(fields[from]!.label), place: to + 1 }))
    // The focus stays with the field. At an end only the other button still works.
    const way = to === 0 ? 'down' : to === fields.length - 1 ? 'up' : to < from ? 'up' : 'down'
    focusNext.current = `${fields[from]!.id}-${way}`
  }

  const lastName = (id: string) => nameFields.includes(id) && !fields.some((f) => f.id !== id && nameFields.includes(f.id) && !f.hidden)
  return (
    <>
      <Panel title={t('setup.fields')}>
        <table className="table" ref={table}>
          <thead><tr><th scope="col">{t('setup.field')}</th><th scope="col">{t('setup.shown')}</th><th scope="col">{t('setup.required')}</th><th scope="col">{t('setup.order')}</th></tr></thead>
          <tbody>
            {fields.map((f, i) => {
              const field = t(f.label)
              return (
                <tr key={f.id}>
                  <th scope="row">{field}</th>
                  <td><input type="checkbox" aria-label={t('setup.showField', { field })} checked={!f.hidden} disabled={!f.hidden && lastName(f.id)} onChange={(e) => set(f.id, { hidden: !e.target.checked, required: e.target.checked && f.required })} /></td>
                  <td><input type="checkbox" aria-label={t('setup.requireField', { field })} checked={!!f.required} disabled={f.hidden} onChange={(e) => set(f.id, { required: e.target.checked })} /></td>
                  <td>
                    <div className="actions">
                      <Button kind="other" data-move={`${f.id}-up`} disabled={i === 0} aria-label={t('setup.upField', { field })} onClick={() => move(i, i - 1)}>{t('setup.up')}</Button>
                      <Button kind="other" data-move={`${f.id}-down`} disabled={i === fields.length - 1} aria-label={t('setup.downField', { field })} onClick={() => move(i, i + 1)}>{t('setup.down')}</Button>
                    </div>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </Panel>
      <p className="hidden" role="status">{moved}</p>
      <p className="hint">{t('setup.namesStay')}</p>
      <Panel title={t('setup.preview')}>
        <p className="hint">{t('setup.previewHint')}</p>
        <div className="form">
          {fields.filter((f) => !f.hidden).map((f) => (
            <div key={f.id} className={f.kind === 'longText' ? 'wide' : undefined}>
              <OneField field={f} value={tried[f.id] ?? ''} onChange={(value) => setTried((d) => ({ ...d, [f.id]: value }))} />
            </div>
          ))}
        </div>
      </Panel>
    </>
  )
}

export const patientForm: Kind<PatientFormSetup> = {
  name: 'patient-form',
  recordType: 'Questionnaire',
  title: 'setup.patientForm',
  usual: usualPatientForm,
  starts: [
    { label: 'setup.start.usual', setup: usualPatientForm },
    { label: 'setup.start.short', setup: { fields: [{ id: 'givenName' }, { id: 'familyName' }, { id: 'phone' }, { id: 'birthDate', hidden: true }, { id: 'gender', hidden: true }, { id: 'address', hidden: true }] } },
  ],
  Editor: PatientFormEditor,
  summary: (setup, t) => t('setup.fieldCount', { count: setup.fields.filter((f) => !f.hidden).length }),
}
