import { later, match } from '@openfmr/kit'
import { may } from '../rights'

const Day = later<{ rights?: string }>(() => import('./Day'))
const Book = later<{ patientId?: string }>(() => import('./Book'))
const Change = later<{ id: string; rights?: string }>(() => import('./Change'))

export function appointmentScreen(path: string, rights?: string) {
  if (path === '/appointments') return <Day rights={rights} />
  if (path === '/appointments/new') return <Book />
  const of = match('/appointments/new/:patient', path)
  if (of) return <Book patientId={of.patient} />
  const one = match('/appointments/:id', path)
  return one && <Change id={one.id!} rights={rights} />
}
export const maySeeAppointments = (rights?: string) => may(rights, 'rs', 'Appointment')

/** What a patient still has before them, on the patient's screen. */
export const NextAppointments = later<{ patientId: string }>(() => import('./Next'), { quiet: true })
