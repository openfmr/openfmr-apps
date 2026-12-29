import { later } from '@openfmr/kit'
import type { Kind } from '../setup/setups'
import { usualDashboard, type DashboardSetup } from './blocks'

const short = [{ id: 'notice', required: true }, { id: 'find' }]

export const dashboard: Kind<DashboardSetup> = {
  name: 'dashboard',
  recordType: 'Basic',
  title: 'dashboard.setup',
  usual: usualDashboard,
  starts: [
    { label: 'dashboard.start.usual', setup: usualDashboard },
    { label: 'dashboard.start.short', setup: { roles: { staff: short, nurse: short, doctor: short, administrator: short } } },
  ],
  Editor: later(() => import('./DashboardSetup')),
  summary: (setup, t) => (Object.keys(usualDashboard.roles) as (keyof typeof usualDashboard.roles)[])
    .map((role) => `${t(`role.${role}`)}: ${(setup.roles[role] ?? usualDashboard.roles[role]).length}`).join(', '),
}
