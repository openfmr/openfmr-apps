import { later } from '@openfmr/kit'
import { may } from '../rights'

const Day = later(() => import('./Day'))

export const appointmentScreen = (path: string) => (path === '/appointments' ? <Day /> : null)
export const maySeeAppointments = (rights?: string) => may(rights, 'rs', 'Appointment')
