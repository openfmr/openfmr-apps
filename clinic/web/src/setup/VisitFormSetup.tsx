import { Field, Panel } from '@openfmr/kit'
import { EditFields } from '../forms/EditFields'
import { useEditorText } from '../forms/editorText'
import { FieldTable } from '../forms/FieldTable'
import { Preview } from '../forms/Preview'
import { useUnitName } from '../visits/rows'
import { hasLower } from '../visits/values'
import { clinicVitals, ownFields, type VisitFormSetup, type VitalSetup } from './visitForm'

/** The vital signs and the clinic's own fields of a visit. */
export default function VisitFormEditor({ setup, onChange }: { setup: VisitFormSetup; onChange: (setup: VisitFormSetup) => void }) {
  const { t } = useEditorText()
  const unitName = useUnitName()
  const vitals = clinicVitals(setup)
  // Those that are newer than the clinic's setup are offered too.
  const rows = vitals.map((v) => setup.vitals.find((s) => s.id === v.id) ?? { id: v.id, hidden: true })
  const vitalOf = (row: VitalSetup) => vitals.find((v) => v.id === row.id)!
  const nameOf = (row: VitalSetup) => t(vitalOf(row).label)
  const unitOf = (row: VitalSetup) => {
    const { units, defaultUnit } = vitalOf(row)
    const names = units.map((u) => ({ code: u.code, name: `\u2068${unitName(u.code, u.label)}\u2069` }))
    if (names.length < 2) return names[0]?.name
    const choose = (unit: string) => onChange({ ...setup, vitals: rows.map((r) => {
      const { unit: _, ...rest } = r
      return r !== row ? r : unit === units[0]!.code ? rest : { ...rest, unit }
    }) })
    return (
      <div className="field">
        <select aria-label={t('fields.unitOf', { field: nameOf(row) })} value={defaultUnit} onChange={(e) => choose(e.target.value)}>
          {names.map((u) => <option key={u.code} value={u.code}>{u.name}</option>)}
        </select>
      </div>
    )
  }
  return (
    <>
      <Panel title={t('fields.vitals')}>
        <FieldTable rows={rows} heading={t('fields.vital')} label={t('fields.vitals')} nameOf={nameOf} more={[{ heading: t('fields.unit'), cell: unitOf }]} onChange={(vitals) => onChange({ ...setup, vitals })} />
      </Panel>
      <p className="hint">{t('fields.vitalsStay')}</p>
      <EditFields title={t('fields.own')} fields={setup.fields} onChange={(fields) => onChange({ ...setup, fields })} />
      <Preview fields={ownFields(setup)} hint={t('fields.visitHint')}>
        {vitals.filter((v) => !v.hidden).flatMap((v) => {
          const label = t(v.label)
          const boxes = hasLower(v) ? [t('visits.upper', { name: label }), t('visits.lower', { name: label })] : [label]
          const unit = ` (\u2068${unitName(v.defaultUnit, v.units.find((u) => u.code === v.defaultUnit)!.label)}\u2069)`
          return boxes.map((box) => <Field key={box} label={v.required ? t('patients.required', { field: box + unit }) : box + unit} inputMode="decimal" autoComplete="off" maxLength={20} />)
        })}
      </Preview>
    </>
  )
}
