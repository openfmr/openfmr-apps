import { useEffect, useId, useRef, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode } from 'react'
import { Problem } from './api'
import { useText } from './i18n'

export function Button({ kind = 'main', busy, children, ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { kind?: 'main' | 'other'; busy?: boolean }) {
  return (
    <button type="button" className={`button ${kind}`} aria-disabled={busy || undefined} {...rest} onClick={busy ? (e) => e.preventDefault() : rest.onClick}>
      {children}
    </button>
  )
}

export function Field({ label, hint, error, ...rest }: InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: string; error?: string }) {
  const id = useId()
  const about = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(' ')
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {hint && <p id={`${id}-hint`} className="hint">{hint}</p>}
      <input id={id} dir="auto" aria-describedby={about || undefined} aria-invalid={error ? true : undefined} {...rest} />
      {error && <p id={`${id}-error`} className="mistake">{error}</p>}
    </div>
  )
}

/** The heading of a screen. It takes the focus, so that a screen reader says where you are. */
export function Title({ children }: { children: ReactNode }) {
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => heading.current?.focus(), [])
  return <h1 ref={heading} tabIndex={-1}>{children}</h1>
}

/** Explains what went wrong, in the words `problem.<code>` of the app. */
export function ProblemNotice({ error, retry }: { error: unknown; retry?: () => void }) {
  const { t, has } = useText()
  const code = error instanceof Problem ? error.code : 'internal'
  return (
    <div className="notice" role="alert">
      <p>{t(has(`problem.${code}`) ? `problem.${code}` : 'problem.internal')}</p>
      {retry && <Button kind="other" onClick={retry}>{t('tryAgain')}</Button>}
    </div>
  )
}

export function LanguageChoice() {
  const { t, language, languages, setLanguage } = useText()
  return (
    <select className="language" aria-label={t('language')} value={language} onChange={(e) => setLanguage(e.target.value)}>
      {languages.map((l) => <option key={l.code} value={l.code} lang={l.code}>{l.name}</option>)}
    </select>
  )
}
