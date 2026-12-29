import { useEffect, useState } from 'react'
import { read, type Saved } from './details'

/** Reads one patient. */
export function usePatient(id: string) {
  const [saved, setSaved] = useState<Saved>()
  const [error, setError] = useState<unknown>()
  const [tries, setTries] = useState(0)
  useEffect(() => {
    const stop = new AbortController()
    setError(undefined)
    read(id, stop.signal).then(setSaved, (e: unknown) => {
      if (!stop.signal.aborted) setError(e)
    })
    return () => stop.abort()
  }, [id, tries])
  return { saved, error, again: () => setTries(tries + 1) }
}
