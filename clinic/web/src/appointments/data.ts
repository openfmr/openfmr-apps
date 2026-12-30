import { call, whenPersonLeaves } from '@openfmr/kit'
import { useEffect, useState } from 'react'
import type { Line } from '../patients/details'
import { here } from './when'

export type State = 'booked' | 'arrived' | 'missed' | 'cancelled'
export type Appointment = {
  id: string; version: string; patient: Line; staff?: { id: string; name: string }; /** With an offset. */ start: string; minutes: number
  reason?: string; state: State; cancelReason?: string; visitId?: string; /** When the visit started. */ arrived?: string; finished?: boolean
}
type Closed = { from: string; to?: string; name?: string }
/** Without a `zone` the clinic has not chosen one, and that of this computer counts. */
export type DayAnswer = { appointments: Appointment[]; day: string; today: string; zone?: string; closed?: Closed; read: string }
export type Free = { times: string[]; minutes: number; open: { from: string; to: string }[]; closed?: Closed; day: string; zone?: string }

/** All appointments that touch a day. An empty day is today in the clinic. */
export const readDay = (day: string, staffId: string, signal?: AbortSignal) => call<DayAnswer>('POST', '/api/appointments/search', { day, staffId, zone: here }, signal)
export const readFree = (day: string, staffId: string, minutes: number, except: string, signal?: AbortSignal) =>
  call<Free>('POST', '/api/appointments/free', { day, staffId, minutes, except, zone: here }, signal)
export const readOne = (id: string) => call<Appointment & { zone?: string }>('GET', `/api/appointments/${id}`)
export const setState = (of: Appointment, state: State, reason: string, despite: string[]) =>
  call<Appointment & { zone?: string }>('POST', `/api/appointments/${of.id}/state`, { state, reason, despite, version: of.version })

export type Colleague = { id: string; name: string; bookable?: boolean }
export function useStaff() {
  const [people, setPeople] = useState<Colleague[]>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  useEffect(() => {
    const stop = new AbortController()
    setError(undefined)
    call<{ people: Colleague[] }>('GET', '/api/staff', undefined, stop.signal).then((a) => setPeople(a.people), (e) => stop.signal.aborted || setError(e))
    return () => stop.abort()
  }, [again])
  return { people, error, again: () => setAgain((n) => n + 1) }
}

/** The day and the person that somebody looked at last, for when they come back from booking. */
export const view = { day: '', staffId: '' }
whenPersonLeaves(() => Object.assign(view, { day: '', staffId: '' }))
