import { regional } from '@openfmr/kit'

// Times are always shown as the clock on the wall of the clinic has them, never that of the
// computer. While the clinic has not chosen its time zone, nobody knows better than the computer.

/** The time zone of this computer. */
export const here = Intl.DateTimeFormat().resolvedOptions().timeZone

function format(moment: string | number, language: string, zone: string | undefined, how: Intl.DateTimeFormatOptions) {
  const at = new Date(moment)
  try {
    return new Intl.DateTimeFormat(regional(language), { ...how, timeZone: zone || here }).format(at)
  } catch {
    return new Intl.DateTimeFormat(regional(language), { ...how, timeZone: 'UTC', timeZoneName: 'short' }).format(at) // an old browser that does not know the zone
  }
}

export const clock = (moment: string, language: string, zone?: string) => format(moment, language, zone, { hour: '2-digit', minute: '2-digit' })
/** Tells the two apart when an hour comes twice. */
export const clockWithZone = (moment: string, language: string, zone?: string) => format(moment, language, zone, { hour: '2-digit', minute: '2-digit', timeZoneName: 'short' })
export const dayAndClock = (moment: string, language: string, zone?: string) => format(moment, language, zone, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })

/** Day and time in the clinic, as "2027-01-31" and "08:30". Sweden writes them so. */
export function onTheWall(moment: string | number, zone?: string) {
  const [day = '', time = ''] = new Intl.DateTimeFormat('sv-SE', { timeZone: zone || here, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(new Date(moment)).split(' ')
  return { day, time }
}

/** Whether the clock of this computer shows something else than that of the clinic, now or on a day. */
export const differs = (zone: string | undefined, day: string) => !!zone && [Date.now(), Date.parse(`${day}T12:00Z`)].some((at) => onTheWall(at, zone).time !== onTheWall(at).time)

export const nextDay = (day: string, days: number) => new Date(Date.parse(`${day}T00:00Z`) + days * 86_400_000).toISOString().slice(0, 10)

export const longDay = (day: string, language: string) =>
  new Intl.DateTimeFormat(regional(language), { timeZone: 'UTC', weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(`${day}T00:00Z`))
