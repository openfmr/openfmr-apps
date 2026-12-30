import { Link, useText } from '@openfmr/kit'
import { Extent, Loaded, Name } from '../dashboard/DataBlock'
import { readDay, type DayAnswer } from './data'
import { StateOf, ZoneNotice } from './parts'
import { clock } from './when'

const most = 10
const ask = (signal: AbortSignal) => readDay('', '', signal)

/** The block of the start page: who is still to come or here. What is over has no place in it. */
export function AppointmentsToday() {
  const { t, language } = useText()
  return (
    <Loaded<DayAnswer> id="appointments" ask={ask}>
      {({ appointments, zone, read, day }) => {
        const open = appointments.filter((a) => a.state === 'booked' || (a.state === 'arrived' && !a.finished))
        return (
          <>
            <Extent of={{ lines: open.slice(0, most), more: open.length > most, total: open.length }} />
            {open.length > 0 && (
              <table className="table" aria-label={t('dashboard.block.appointments')}>
                <thead><tr><th scope="col">{t('patients.name')}</th><th scope="col">{t('appointments.time')}</th><th scope="col">{t('appointments.state')}</th></tr></thead>
                <tbody>
                  {open.slice(0, most).map((a) => (
                    <tr key={a.id}>
                      <td><Name of={a.patient} href={a.visitId ? `/visits/${a.visitId}` : `/appointments/${a.id}`} /></td>
                      <td>{clock(a.start, language, zone)}{a.staff?.name && <div className="hint"><bdi>{a.staff.name}</bdi></div>}</td>
                      <td><StateOf of={a} read={read} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <p><Link href="/appointments">{t('appointments.all')}</Link></p>
            <ZoneNotice zone={zone} day={day} />
          </>
        )
      }}
    </Loaded>
  )
}
