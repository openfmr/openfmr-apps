import { call, ProblemNotice, regional, useText } from '@openfmr/kit'
import { createContext, useCallback, useEffect, useState, type ReactNode } from 'react'

export const kinds = ['theme', 'patient-form', 'visit-form', 'workflow', 'dashboard'] as const

export type Session = { loggedIn: boolean; login: string; userName?: string; roles?: string[] }
export const Who = createContext<Session>({ loggedIn: false, login: '' })

/** An amount is a whole number of the smallest part of the currency. */
export function useMoney() {
  const { t, language } = useText()
  return (amount: number, currency: string, free = false) =>
    free && amount === 0 ? t('free') : new Intl.NumberFormat(regional(language), { style: 'currency', currency, currencyDisplay: 'code' }).format(amount / 100)
}

/** "12.50" as 1250, or NaN. */
export function readAmount(text: string) {
  const parts = /^\s*(\d{1,9})(?:[.,](\d{1,2}))?\s*$/.exec(text)
  return parts ? Number(parts[1]) * 100 + Number((parts[2] ?? '').padEnd(2, '0')) : NaN
}

/** Loads something, and shows that it is loading or what went wrong. */
export function useLoaded<T>(address: string) {
  const { t } = useText()
  const [data, setData] = useState<T>()
  const [error, setError] = useState<unknown>()
  const load = useCallback(async () => {
    setError(undefined)
    try {
      setData(await call<T>('GET', address))
    } catch (e) {
      setError(e)
    }
  }, [address])
  useEffect(() => void load(), [load])
  const instead: ReactNode = error !== undefined ? <ProblemNotice error={error} retry={load} /> : data ? null : <p role="status">{t('loading')}</p>
  return { data, setData, load, instead }
}

/** Runs one thing at a time, and keeps what went wrong. */
export function useWork() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  async function work(f: () => Promise<unknown>) {
    setBusy(true)
    setError(undefined)
    try {
      await f()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, work }
}

export type SetupFile = { openfmr: 'setup'; kind: string; setup: unknown }

export function saveFile(name: string, content: unknown) {
  const address = URL.createObjectURL(new Blob([JSON.stringify(content, null, 2)], { type: 'application/json' }))
  const link = Object.assign(document.createElement('a'), { href: address, download: name })
  link.click()
  setTimeout(() => URL.revokeObjectURL(address), 10_000)
}
