import { later } from '@openfmr/kit'

const Staff = later(() => import('./Staff'))

export const staffScreen = (path: string) => (path === '/setup/staff' ? <Staff /> : null)
