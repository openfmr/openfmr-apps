import { Panel, useText } from '@openfmr/kit'
import { useState, type ReactNode } from 'react'
import type { FieldSetup } from './fields'
import { OneField } from './OneField'

/** The form as people will see it, to be tried but not saved. */
export function Preview({ fields, hint, children }: { fields: FieldSetup[]; hint?: string; children?: ReactNode }) {
  const { t } = useText()
  const [tried, setTried] = useState<Record<string, string>>({})
  return (
    <Panel title={t('setup.preview')}>
      <p className="hint">{hint ?? t('setup.previewHint')}</p>
      <div className="form">
        {children}
        {fields.filter((f) => !f.hidden).map((f) => (
          <div key={f.id} className={f.kind === 'longText' ? 'wide' : undefined}>
            <OneField field={f} value={tried[f.id] ?? ''} onChange={(value) => setTried((d) => ({ ...d, [f.id]: value }))} />
          </div>
        ))}
      </div>
    </Panel>
  )
}
