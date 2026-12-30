import { useText } from '@openfmr/kit'

type Words = Record<string, string>
type FormField = { id: string; kind?: string; label?: Words; options?: { label: Words }[]; hidden?: boolean; required?: boolean }
type Step = { id: string; names?: Words; parts: string[]; role?: string; hidden?: boolean; required?: boolean }

/** What is in a setup, for people. The words of the clinic app are not here, so its own parts show their names. */
export function Contents({ kind, setup }: { kind: string; setup: any }) {
  const { t, language } = useText()
  const say = (words: Words | undefined, otherwise: string) => words?.[language] ?? Object.values(words ?? {})[0] ?? plain(otherwise)
  const yes = (is?: boolean) => t(is ? 'yes' : 'no')
  const table = (heads: string[], rows: (string | number)[][], label: string) => (
    <div className="wide-table" tabIndex={0} role="region" aria-label={label}>
      <table className="table">
        <thead><tr>{heads.map((h) => <th key={h} scope="col">{h}</th>)}</tr></thead>
        <tbody>{rows.map((r, i) => <tr key={i}>{r.map((c, j) => (j ? <td key={j}><bdi>{c}</bdi></td> : <th key={j} scope="row"><bdi>{c}</bdi></th>))}</tr>)}</tbody>
      </table>
    </div>
  )
  if (kind === 'theme') {
    const rows = Object.entries(setup).flatMap(([name, value]) => (value && typeof value === 'object'
      ? Object.entries(value).map(([part, colour]) => [`${plain(name)}: ${plain(part)}`, String(colour)]) : [[plain(name), String(value)]]))
    return table([t('inside.part'), t('inside.value')], rows, t('item.contents'))
  }
  if (kind === 'workflow') {
    return <>{(setup.types as { id: string; names?: Words; hidden?: boolean; steps: Step[] }[]).filter((v) => !v.hidden).map((v) => (
      <div key={v.id} className="part">
        <h3><bdi>{say(v.names, t('inside.visit'))}</bdi></h3>
        {table([t('inside.step'), t('inside.records'), t('inside.role'), t('inside.required')],
          v.steps.filter((s) => !s.hidden).map((s, i) => [`${i + 1}. ${say(s.names, s.parts.join(', '))}`, s.parts.join(', '), s.role ? t(`inside.role.${s.role}`) : '', yes(s.required)]), say(v.names, t('inside.visit')))}
      </div>
    ))}</>
  }
  if (kind === 'dashboard') {
    return table([t('inside.role'), t('inside.part')], Object.entries(setup.roles as Record<string, { id: string }[]>).map(([role, blocks]) => [t(`inside.role.${role}`), blocks.map((b) => b.id).join(', ')]), t('item.contents'))
  }
  const fields = [...(setup.vitals ?? []), ...(setup.fields ?? [])] as FormField[]
  return table([t('inside.part'), t('inside.shown'), t('inside.required'), t('inside.choices')],
    fields.map((f) => [say(f.label, f.id), yes(!f.hidden), yes(f.required), (f.options ?? []).map((o) => say(o.label, '')).join(', ')]), t('item.contents'))
}

/** "familyName" as "family name". */
const plain = (name: string) => name.replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase()
