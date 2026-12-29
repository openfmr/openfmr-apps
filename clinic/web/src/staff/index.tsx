import { later, match } from '@openfmr/kit'

const Staff = later(() => import('./Staff'))
const EditPerson = later<{ id?: string }>(() => import('./EditPerson'))

export function staffScreen(path: string) {
  if (path === '/setup/staff') return <Staff />
  if (path === '/setup/staff/new') return <EditPerson />
  const one = match('/setup/staff/:id', path)
  return one && <EditPerson id={one.id!} />
}
