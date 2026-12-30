import { later } from '@openfmr/kit'
import { roles } from '../roles'
import { sameSetup, type Kind } from '../setup/setups'
import { blocksOf, usualDashboard, type DashboardSetup } from './blocks'

const short = [{ id: 'notice', required: true }, { id: 'find' }]

export const dashboard: Kind<DashboardSetup> = {
  name: 'dashboard',
  recordType: 'Basic',
  title: 'dashboard.setup',
  usual: usualDashboard,
  shared: { own: ['notice'] },
  starts: [
    { label: 'dashboard.start.usual', setup: usualDashboard },
    { label: 'dashboard.start.short', setup: { roles: { staff: short, nurse: short, doctor: short, administrator: short } } },
  ],
  Editor: later(() => import('./DashboardSetup')),
  effect: (before, after, t, mine) => {
    const seen = (setup: DashboardSetup, role: typeof mine) => blocksOf(setup, role).map((b) => (b.id === 'notice' ? { ...b, text: setup.notice } : b))
    const changed = roles.filter((role) => !sameSetup(seen(before, role), seen(after, role)))
    if (!changed.length) return ''
    const said = t('dashboard.changedFor', { roles: changed.map((role) => t(`role.${role}`)).join(', ') })
    return changed.includes(mine) ? said : `${said} ${t('dashboard.notYours', { role: t(`role.${mine}`) })}`
  },
  summary: (setup, t) => (Object.keys(usualDashboard.roles) as (keyof typeof usualDashboard.roles)[])
    .map((role) => `${t(`role.${role}`)}: ${(setup.roles[role] ?? usualDashboard.roles[role]).length}`).join(', '),
}
