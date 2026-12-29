import { Boundary, Button, later, Link, Page, Panel, recall, remember, useText } from '@openfmr/kit'
import { useState } from 'react'
import { PatientList } from '../patients/Patients'
import type { Role } from '../roles'
import { maySetUp } from '../setup'
import { useSetup } from '../setup/InUse'
import { arranged, blocksOf, written, type Block, type DashboardSetup, type Placed } from './blocks'
import './dashboard.css'

const DataBlock = later<{ id: string; rights?: string }>(() => import('./DataBlock'), { quiet: true })
const Arrange = later<{ blocks: Placed[]; onChange: (blocks: Placed[]) => void }>(() => import('./Arrange'))

/** What someone sees first: the blocks that the clinic chose for their role, in their own order. */
export function Dashboard({ role, rights }: { role: Role; rights?: string }) {
  const { t } = useText()
  // If it can't be read just now, a message says so. People can still find their patients.
  const { setup, unreachable } = useSetup<DashboardSetup>({ name: 'dashboard' })
  // For each role, because people with different work can share a computer.
  const kept = `dashboard.${role}`
  const [own, setOwn] = useState(() => recall(kept))
  const [arranging, setArranging] = useState(false)
  const blocks = arranged(blocksOf(setup, role), own)
  function keep(next: string) {
    remember(kept, next)
    setOwn(next)
  }
  return (
    <>
      {unreachable}
      <Page title={t('patients.title')} tab={t('patients.title')} actions={(
        <>
          <Link className="button main" href="/patients/new">{t('patients.new')}</Link>
          <Button kind="other" aria-expanded={arranging} onClick={() => setArranging(!arranging)}>{t('dashboard.arrange')}</Button>
        </>
      )}>
        {arranging && (
          <Panel title={t('dashboard.arrange')} actions={<Button kind="other" onClick={() => keep('')}>{t('mode.clinic')}</Button>}>
            <p className="hint">{t('settings.onlyYou')}</p>
            <Arrange blocks={blocks} onChange={(next) => keep(written(next))} />
            {maySetUp(rights) && <p>{t('dashboard.more')} <Link href="/setup/dashboard">{t('dashboard.moreLink')}</Link></p>}
          </Panel>
        )}
        <Blocks blocks={blocks.filter((b) => !b.hidden)} notice={setup?.notice} rights={rights} />
      </Page>
    </>
  )
}

/** On a wide screen, what comes after the list of patients stands beside it, because that list is long. */
export function Blocks({ blocks, notice, rights }: { blocks: Block[]; notice?: string; rights?: string }) {
  const { t } = useText()
  const find = blocks.findIndex((b) => b.id === 'find')
  const show = ({ id }: Block) => id === 'notice'
    ? notice?.trim() && <Panel key={id} title={t('dashboard.block.notice')}><p className="dashboard-notice" dir="auto">{notice}</p></Panel>
    : <Boundary key={id}><DataBlock id={id} rights={rights} /></Boundary>
  const after = blocks.slice(find + 1)
  return (
    <>
      {blocks.slice(0, find).map(show)}
      <div className="dashboard">
        <div className="dashboard-blocks"><PatientList /></div>
        {after.length > 0 && <div className="dashboard-blocks">{after.map(show)}</div>}
      </div>
    </>
  )
}
