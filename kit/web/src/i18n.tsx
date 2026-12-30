import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { recall, remember } from './remember'

export type Messages = Record<string, string>
/** The languages of an app, by their code. The first one is used when none fits. */
export type Languages<M extends Messages> = Record<string, { name: string; messages: M }>

type Text = {
  language: string
  languages: { code: string; name: string }[]
  setLanguage: (code: string) => void
  t: (key: string, values?: Record<string, string | number>) => string
  has: (key: string) => boolean
}

const Context = createContext<Text | null>(null)

function firstLanguage(codes: string[]) {
  const wanted = [recall('language'), ...navigator.languages]
  for (const w of wanted) {
    const found = codes.find((c) => c === w) ?? codes.find((c) => c.split('-')[0] === w.split('-')[0])
    if (found) return found
  }
  return codes[0]!
}

function direction(code: string): string {
  const locale = new Intl.Locale(code) as Intl.Locale & { getTextInfo?: () => { direction: string }; textInfo?: { direction: string } }
  const info = locale.getTextInfo?.() ?? locale.textInfo
  return info?.direction ?? (/^(ar|dv|fa|he|ps|sd|ug|ur|yi)\b/.test(code) ? 'rtl' : 'ltr')
}

export function TextProvider({ languages, children }: { languages: Languages<Messages>; children: ReactNode }) {
  const [language, choose] = useState(() => firstLanguage(Object.keys(languages)))
  useEffect(() => {
    document.documentElement.lang = language
    document.documentElement.dir = direction(language)
  }, [language])
  const text = useMemo<Text>(() => {
    const messages = languages[language]!.messages
    return {
      language,
      languages: Object.entries(languages).map(([code, l]) => ({ code, name: l.name })),
      setLanguage(code) {
        remember('language', code)
        choose(code)
      },
      has: (key) => key in messages,
      t: (key, values = {}) => (messages[key] ?? key).replace(/\{(\w+)\}/g, (all, name) => String(values[name] ?? all)),
    }
  }, [language, languages])
  return <Context value={text}>{children}</Context>
}

export function useText() {
  const text = useContext(Context)
  if (!text) throw new Error('TextProvider is missing')
  return text
}

// "en" alone would mean American dates. The browser knows which English a person uses.
export const regional = (language: string) => navigator.languages.find((l) => l.split('-')[0] === language) ?? language

/** Shows a FHIR date, which may be only a year or a month. It never shifts to another day. */
export function formatDate(date: string, language: string) {
  const [year, month, day] = date.split('-').map(Number)
  if (!year) return date
  const at = new Date(Date.UTC(2000, (month ?? 1) - 1, day ?? 1))
  at.setUTCFullYear(year)
  return new Intl.DateTimeFormat(regional(language), {
    timeZone: 'UTC',
    year: 'numeric',
    ...(month && { month: 'long' }),
    ...(day && { day: 'numeric' }),
  }).format(at)
}

/** Shows a moment, such as when a visit began, in the time zone of this device. */
export function formatDateTime(moment: string, language: string) {
  if (!moment.includes('T')) return formatDate(moment, language) // only a day, which is the same in every time zone
  const at = new Date(moment)
  if (Number.isNaN(at.getTime())) return moment
  return new Intl.DateTimeFormat(regional(language), { dateStyle: 'medium', timeStyle: 'short' }).format(at)
}
