import { Component, useEffect, useId, useRef, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes, createElement, useState, type ComponentType } from 'react'
import { Problem } from './api'
import { useText } from './i18n'

export function Button({ kind = 'main', busy, children, ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { kind?: 'main' | 'other' | 'bar'; busy?: boolean }) {
  return (
    <button type="button" className={`button ${kind}`} aria-disabled={busy || undefined} {...rest} onClick={busy ? (e) => e.preventDefault() : rest.onClick}>
      {children}
    </button>
  )
}

type Labels = { label: string; hint?: string; error?: string }

function describedBy(id: string, { hint, error }: Labels) {
  return [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(' ') || undefined
}

function Labelled({ id, label, hint, error, children }: Labels & { id: string; children: ReactNode }) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {hint && <p id={`${id}-hint`} className="hint">{hint}</p>}
      {children}
      {error && <p id={`${id}-error`} className="mistake">{error}</p>}
    </div>
  )
}

export function Field({ label, hint, error, ...rest }: InputHTMLAttributes<HTMLInputElement> & Labels) {
  const id = useId()
  const labels = { label, hint, error }
  return (
    <Labelled id={id} {...labels}>
      <input id={id} dir="auto" aria-describedby={describedBy(id, labels)} aria-invalid={error ? true : undefined} {...rest} />
    </Labelled>
  )
}

export function LongField({ label, hint, error, ...rest }: TextareaHTMLAttributes<HTMLTextAreaElement> & Labels) {
  const id = useId()
  const labels = { label, hint, error }
  return (
    <Labelled id={id} {...labels}>
      <textarea id={id} dir="auto" rows={5} aria-describedby={describedBy(id, labels)} aria-invalid={error ? true : undefined} {...rest} />
    </Labelled>
  )
}

/** One of a few answers, all of them visible. `value` is '' while nothing is chosen. An option may have the value '' too. */
export function Choice<V extends string>({ label, hint, error, options, value, required, readOnly, onChange }: Labels & { required?: boolean; readOnly?: boolean; options: { value: V; label: string }[]; value: V | ''; onChange: (value: V) => void }) {
  const id = useId()
  return (
    <fieldset role="radiogroup" className="field choice" aria-describedby={describedBy(id, { label, hint, error })}
      aria-invalid={error ? true : undefined} aria-required={required} aria-readonly={readOnly}>
      <legend>{label}</legend>
      {hint && <p id={`${id}-hint`} className="hint">{hint}</p>}
      <div className="options">
        {options.map((o) => (
          <label key={o.value}>
            <input type="radio" name={id} checked={o.value === value} onChange={() => readOnly || onChange(o.value)} />
            {o.label}
          </label>
        ))}
      </div>
      {error && <p id={`${id}-error`} className="mistake">{error}</p>}
    </fieldset>
  )
}

/** The words for a mistake in one field, for its `error`. They are `field.<name>`, or else `field.invalid`. */
export function useMistakes(error: unknown) {
  const { t, has } = useText()
  return (name: string) => {
    if (!(error instanceof Problem) || !error.fields.some((f) => f.name === name)) return undefined
    return t(has(`field.${name}`) ? `field.${name}` : 'field.invalid')
  }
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

/** Shows a notice in place of a screen that failed, so that the rest of the app goes on working. */
export class Boundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }
  static getDerivedStateFromError() {
    return { failed: true }
  }
  render() {
    return this.state.failed ? <div className="content"><ProblemNotice error={undefined} retry={() => this.setState({ failed: false })} /></div> : this.props.children
  }
}

/**
 * A part of the app that loads only when somebody opens it. Unlike lazy() of React it says that it
 * is loading, and can be tried again if the connection failed. With `quiet` screen readers don't
 * announce that it is loading: for one of several parts of a screen, which would talk over each other.
 */
export function later<P extends object>(load: () => Promise<{ default: ComponentType<P> }>, { quiet = false } = {}): ComponentType<P> {
  let ready: ComponentType<P> | undefined
  return function Later(props: P) {
    const { t } = useText()
    const [, show] = useState(0)
    const [failed, setFailed] = useState(false)
    const [again, setAgain] = useState(0)
    useEffect(() => {
      if (ready) return
      let open = true
      setFailed(false)
      load().then(
        (part) => { ready = part.default; if (open) show((n) => n + 1) },
        () => { if (open) setFailed(true) },
      )
      return () => { open = false }
    }, [again])
    if (ready) return createElement(ready, props)
    return <div className="content">{failed ? <ProblemNotice error={new Problem('part_missing')} retry={() => setAgain((n) => n + 1)} /> : <p role={quiet ? undefined : 'status'}>{t('loading')}</p>}</div>
  }
}

export function LanguageChoice() {
  const { t, language, languages, setLanguage } = useText()
  return (
    <select className="language" aria-label={t('language')} value={language} onChange={(e) => setLanguage(e.target.value)}>
      {languages.map((l) => <option key={l.code} value={l.code} lang={l.code}>{l.name}</option>)}
    </select>
  )
}
