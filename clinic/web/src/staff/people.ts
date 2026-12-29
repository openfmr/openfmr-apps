import { call } from '@openfmr/kit'
import { useEffect, useState } from 'react'

export type Member = { id: string; version: string; name: string; work: string; bookable: boolean; left: boolean; /** The person at the login server. */ login: string }

export const save = ({ id, ...rest }: Member) => call<Member>('PUT', `/api/staff/${id}`, rest)

/** Everybody, also those who left. */
export function usePeople() {
  const [people, setPeople] = useState<Member[]>()
  const [error, setError] = useState<unknown>()
  const [tries, setTries] = useState(0)
  useEffect(() => {
    const stop = new AbortController()
    setError(undefined)
    call<{ people: Member[] }>('GET', '/api/staff/all', undefined, stop.signal).then((a) => setPeople(a.people), (e) => stop.signal.aborted || setError(e))
    return () => stop.abort()
  }, [tries])
  return { people, error, again: () => setTries((n) => n + 1) }
}
