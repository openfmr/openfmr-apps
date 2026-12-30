import { later } from '@openfmr/kit'
import type { Kind } from './setups'

/** By the clock on the wall. It can end at 24:00. */
export type Span = { from: string; to: string }
/** One day, or several if it has a `to`, which is the last one. */
export type ClosedDays = { from: string; to?: string; name?: string }
/** `week` has seven days, Monday first. */
export type Hours = { minutes?: number; week?: Span[][]; closed?: ClosedDays[] }
/** `people` say only what is different for them, but closed days are added. */
export type AppointmentSetup = Hours & { zone?: string; minutes: number; week: Span[][]; people?: Record<string, Hours> }

// The server has the same usual hours, and a test there reads these two lines.
const day = [{ "from": "08:00", "to": "17:00" }] // as JSON
const week = (one: Span[]) => Array.from({ length: 7 }, () => one)
// No fixed weekend and no holidays, because they differ between countries.
const usual: AppointmentSetup = { minutes: 15, week: week(day) }

export const appointments: Kind<AppointmentSetup> = {
  name: 'appointments',
  recordType: 'Basic',
  title: 'setup.appointments',
  usual,
  starts: [
    { label: 'hours.start.usual', setup: usual },
    { label: 'hours.start.break', setup: { minutes: 15, week: week([{ from: '08:00', to: '12:00' }, { from: '13:00', to: '17:00' }]) } },
  ],
  Editor: later(() => import('./AppointmentSetup')),
  summary: ({ zone, minutes, week }, t) => [zone ?? t('hours.noZone'), t('hours.minutesOf', { minutes }), t('hours.openDays', { count: week.filter((d) => d.length).length })].join(' · '),
}
