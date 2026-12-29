import { useEffect, useState } from 'react'
import { read, type Saved } from './details'

/** Reads one patient, unless `needed` is false. */
export function usePatient(id: string, needed = true) {
  const [saved, setSaved] = useState<Saved>()
  const [error, setError] = useState<unknown>()
  const [tries, setTries] = useState(0)
  useEffect(() => {
    if (!needed) return
    const stop = new AbortController()
    setError(undefined)
    read(id, stop.signal).then(setSaved, (e: unknown) => {
      if (!stop.signal.aborted) setError(e)
    })
    return () => stop.abort()
  }, [id, needed, tries])
  return { saved, error, again: () => setTries(tries + 1) }
}
