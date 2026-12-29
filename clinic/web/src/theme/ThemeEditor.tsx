import { Button, call, Choice, Field, Panel, Problem, ProblemNotice, Status, useText, type Density, type Look, type Mode } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { useWords, type Word } from './editorText'
import { toLogo } from './logo'
import { isColour, Preview } from './Preview'
import type { ThemeSetup } from './theme'
import './theme.css'

type Palette = 'light' | 'dark'
/** What the server says about a setup. Only there is decided what can be read. */
export type Advice = {
  usual: Required<Omit<ThemeSetup, 'name' | 'logo'>> & { name?: string; logo?: string }
  font: string
  wrong: string[]
  unreadable: { mode: Palette; over: Word; under: Word; contrast: number; least: number }[]
  better: Partial<Record<Palette, Record<string, string>>>
}

// In the order of the screen: first what most clinics change.
const colours: Word[] = ['accent', 'accentText', 'bar', 'barText', 'page', 'surface', 'text', 'muted', 'selected', 'line', 'edge', 'ok', 'warn', 'bad', 'practice']

/** Asks what is wrong with the setup, a moment after each change. */
function useAdvice({ logo: _, ...setup }: ThemeSetup) {
  const [advice, setAdvice] = useState<Advice>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  const question = JSON.stringify(setup) // without the logo, which would be sent each time
  const first = useRef(true)
  useEffect(() => {
    const stop = new AbortController()
    const wait = setTimeout(async () => {
      try {
        const answer = await call<Advice>('POST', '/api/look/check', JSON.parse(question), stop.signal)
        if (stop.signal.aborted) return
        setAdvice(answer)
        setError(undefined)
        first.current = false
      } catch (e) {
        if (!stop.signal.aborted) setError(e)
      }
    }, first.current ? 0 : 150)
    return () => {
      clearTimeout(wait)
      stop.abort()
    }
  }, [question, again])
  return { advice, error, retry: () => setAgain((n) => n + 1) }
}

export default function ThemeEditor({ setup, onChange }: { setup: ThemeSetup; onChange: (setup: ThemeSetup) => void }) {
  const { t, language } = useText()
  const w = useWords()
  const { advice, error, retry } = useAdvice(setup)
  const [palette, setPalette] = useState<Palette>('light')
  const [logo, setLogo] = useState<'' | 'added' | 'wrong'>('')
  const state = useRef<HTMLParagraphElement>(null)
  const latest = useRef(setup)
  latest.current = setup

  // A font can have only signs instead of letters, so this screen doesn't use the clinic's.
  useEffect(() => {
    document.documentElement.dataset.usualFont = ''
    return () => void delete document.documentElement.dataset.usualFont
  }, [])

  if (!advice) return error === undefined ? <p role="status">{t('loading')}</p> : <ProblemNotice error={error} retry={retry} />
  const { usual, unreadable, better } = advice
  const wrong = (name: string, word: Word) => (advice.wrong.includes(name) ? w(word) : undefined)

  function set(change: Partial<ThemeSetup>) {
    const all = Object.entries({ ...latest.current, ...change })
    onChange(Object.fromEntries(all.filter(([, v]) => v !== undefined && v !== '')))
  }
  // What is as usual is left out, so that it follows when the usual look changes.
  const unusual = <K extends 'mode' | 'density' | 'navigation'>(name: K, value: ThemeSetup[K]) => set({ [name]: value === usual[name] ? undefined : value })
  function setColours(mode: Palette, change: Record<string, string>) {
    const all = Object.entries({ ...latest.current[mode], ...change }).filter(([name, v]) => v !== '' && v !== usual[mode][name])
    set({ [mode]: all.length ? Object.fromEntries(all) : undefined })
  }
  const useBetter = () => {
    const next = { ...latest.current }
    for (const mode of ['light', 'dark'] as const) if (better[mode]) next[mode] = { ...next[mode], ...better[mode] }
    onChange(next)
    state.current?.focus()
  }
  // Whole numbers of a sensible length. The server decides whether they fit.
  const number = (text: string) => (text === '' ? undefined : Math.max(-999, Math.min(999, Math.round(Number(text)))))
  async function choosePicture(file?: File) {
    if (!file) return
    try {
      set({ logo: await toLogo(file) })
      setLogo('added')
    } catch {
      setLogo('wrong')
    }
  }

  const options = <V extends string>(values: V[], label: (v: V) => string) => values.map((value) => ({ value, label: label(value) }))
  const suggestions = (['light', 'dark'] as const).flatMap((mode) => Object.entries(better[mode] ?? {}).map(([name, value]) => ({ mode, name: name as Word, value })))
  const digits = (n: number) => new Intl.NumberFormat(language, { maximumFractionDigits: 1 }).format(n)
  return (
    <div className="look">
      <div className="look-shown">
        <Panel title={w('preview')}>
          <p className="hint">{w('previewHint')}</p>
          <Preview setup={setup} advice={advice} mode={palette} />
        </Panel>
      </div>
      <div>
        {error !== undefined && !(error instanceof Problem && error.code === 'login_needed') && <ProblemNotice error={error} retry={retry} />}
        <Panel title={w('identity')}>
          <Field label={w('name')} hint={w('nameHint', { usual: usual.name || t('app') })} error={wrong('name', 'nameWrong')} value={setup.name ?? ''} maxLength={80} onChange={(e) => set({ name: e.target.value })} />
          <Field type="file" accept="image/png,image/jpeg,image/webp" label={w('logo')} hint={w('logoHint')} error={logo === 'wrong' ? w('logoWrong') : undefined}
            onChange={(e) => {
              void choosePicture(e.target.files?.[0])
              e.target.value = '' // so that the same file can be chosen again
            }} />
          <p role="status" className="hint">{logo === 'added' && setup.logo && w('logoAdded')}</p>
          {setup.logo && (
            <div className="actions">
              <Button kind="other" onClick={(e) => {
                e.currentTarget.closest('section')?.querySelector<HTMLElement>('[type=file]')?.focus() // the button goes away
                set({ logo: undefined })
              }}>{w('removeLogo')}</Button>
            </div>
          )}
        </Panel>
        <Panel title={w('colours')}>
          <p role="status" ref={state} tabIndex={-1}><Status kind={unreadable.length ? 'bad' : 'ok'}>{w(unreadable.length ? 'unreadable' : 'readable')}</Status></p>
          {unreadable.length > 0 && (
            <>
              <ul className="look-problems">
                {unreadable.slice(0, 4).map((u) => <li key={u.mode + u.over + u.under}>{w('hardOn', { mode: t(`mode.${u.mode}`), over: w(u.over), under: w(u.under), contrast: digits(u.contrast), least: digits(u.least) })}</li>)}
                {unreadable.length > 4 && <li>{w('more', { count: digits(unreadable.length - 4) })}</li>}
              </ul>
              <div className="actions">
                {suggestions.length === 1
                  ? <Button kind="other" onClick={useBetter}>{w('use', { value: suggestions[0]!.value, colour: w(suggestions[0]!.name), mode: t(`mode.${suggestions[0]!.mode}`) })}</Button>
                  : <Button kind="other" onClick={useBetter}>{w('useAll')}</Button>}
              </div>
              {suggestions.length > 1 && <ul className="look-problems">{suggestions.map((s) => <li key={s.mode + s.name}>{w('use', { value: s.value, colour: w(s.name), mode: t(`mode.${s.mode}`) })}</li>)}</ul>}
            </>
          )}
          <Choice<Palette> label={w('palette')} value={palette} options={options(['light', 'dark'], (v) => t(`mode.${v}`))} onChange={setPalette} />
          <table className="table look-colours">
            <thead><tr><th scope="col">{w('colour')}</th><th scope="col">{w('value')}</th></tr></thead>
            <tbody>
              {colours.map((name) => {
                const own = setup[palette]?.[name]
                const value = own ?? usual[palette][name]!
                const mistake = own !== undefined && !isColour(own)
                const hard = unreadable.some((u) => u.mode === palette && (u.over === name || u.under === name)) && own !== undefined
                return (
                  <tr key={name}>
                    <th scope="row">{w(name)}{hard && <> <Status kind="bad">{w('hard')}</Status></>}</th>
                    <td>
                      <div className="field look-value">
                        <input type="color" aria-label={w(name)} value={isColour(value) ? value.toLowerCase() : usual[palette][name]} onChange={(e) => setColours(palette, { [name]: e.target.value })} />
                        <input dir="ltr" aria-label={w('valueOf', { colour: w(name) })} aria-invalid={mistake || undefined} maxLength={7} spellCheck={false} value={value} onChange={(e) => setColours(palette, { [name]: e.target.value.trim().toLowerCase() })} />
                        {own !== undefined && <Button kind="other" aria-label={w('backOf', { colour: w(name) })} onClick={(e) => {
                          (e.currentTarget.previousElementSibling as HTMLElement).focus() // the button goes away
                          setColours(palette, { [name]: '' })
                        }}>{w('back')}</Button>}
                      </div>
                      {mistake && <p className="mistake">{w('valueWrong')}</p>}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </Panel>
        <Panel title={w('layout')}>
          <Choice<Mode> label={w('mode')} hint={w('onlyFirst')} value={setup.mode ?? usual.mode} options={options(['light', 'dark', 'system'], (v) => t(`mode.${v}`))} onChange={(v) => unusual('mode', v)} />
          <Choice<Density> label={w('density')} value={setup.density ?? usual.density} options={options(['compact', 'normal', 'roomy'], (v) => t(`density.${v}`))} onChange={(v) => unusual('density', v)} />
          <Choice<Look['navigation']> label={w('navigation')} value={setup.navigation ?? usual.navigation} options={options(['side', 'top'], (v) => w(v))} onChange={(v) => unusual('navigation', v)} />
          <div className="form">
            <Field type="number" min={80} max={150} label={w('textSize')} hint={w('textSizeHint', { usual: digits(usual.textSize) })} error={wrong('textSize', 'textSizeHint')} value={setup.textSize ?? ''} onChange={(e) => set({ textSize: number(e.target.value) })} />
            <Field type="number" min={0} max={24} label={w('corner')} hint={w('cornerHint', { usual: digits(usual.corner) })} error={wrong('corner', 'cornerHint')} value={setup.corner ?? ''} onChange={(e) => set({ corner: number(e.target.value) })} />
          </div>
          <Field label={w('font')} hint={w('fontHint', { usual: usual.font })} error={wrong('font', 'fontWrong')} maxLength={200} value={setup.font ?? ''} onChange={(e) => set({ font: e.target.value })} />
        </Panel>
      </div>
    </div>
  )
}
