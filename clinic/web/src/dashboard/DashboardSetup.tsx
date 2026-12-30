import { Choice, LongField, Panel, useText } from '@openfmr/kit'
import { useContext, useState } from 'react'
import { MyRole, roles, type Role } from '../roles'
import Arrange from './Arrange'
import { blockIds, blocksOf, type DashboardSetup, type Placed } from './blocks'
import { Blocks } from './Dashboard'
import './setupText'

const longestNotice = 1000

/** The notice for everybody, and the blocks of one role after the other, with a preview. */
export default function DashboardEditor({ setup, onChange }: { setup: DashboardSetup; onChange: (setup: DashboardSetup) => void }) {
  const { t } = useText()
  const mine = useContext(MyRole)
  const [role, setRole] = useState<Role>(mine)
  const shown = blocksOf(setup, role)
  // The setup keeps no place for a block that is not shown, so these come last.
  const blocks: Placed[] = [...shown, ...blockIds.filter((id) => !shown.some((b) => b.id === id)).map((id) => ({ id, hidden: true }))]
  const arrange = (next: Placed[]) => onChange({
    ...setup,
    roles: { ...setup.roles, [role]: next.filter((b) => !b.hidden).map(({ id, required }) => ({ id, ...(required && { required }) })) },
  })
  const write = (notice: string) => onChange({ roles: setup.roles, ...(notice && { notice }) })
  return (
    <>
      <Panel title={t('dashboard.block.notice')}>
        <LongField label={t('dashboard.noticeText')} hint={t('dashboard.noticeHint')} rows={3} maxLength={longestNotice} value={setup.notice ?? ''} onChange={(e) => write(e.target.value)} />
      </Panel>
      <Panel title={t('dashboard.blocks')}>
        <p>{t('dashboard.you', { role: t(`role.${mine}`) })}</p>
        <Choice<Role> label={t('dashboard.role')} hint={t('dashboard.roleHint')} value={role} options={roles.map((r) => ({ value: r, label: t(`role.${r}`) }))} onChange={setRole} />
        <Arrange key={role} requiring blocks={blocks} onChange={arrange} />
        <p className="hint">{t('dashboard.findStays')}</p>
      </Panel>
      <Panel title={t('setup.preview')}>
        <p className="hint">{t('dashboard.previewHint')}</p>
        <Blocks key={role} blocks={shown} notice={setup.notice} />
      </Panel>
    </>
  )
}
