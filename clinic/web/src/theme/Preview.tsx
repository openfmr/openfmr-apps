import { Status, useText } from '@openfmr/kit'
import { useEffect, useRef, type CSSProperties } from 'react'
import { useWords } from './editorText'
import { draw } from './logo'
import type { Advice } from './ThemeEditor'
import type { ThemeSetup } from './theme'

export const isColour = (value?: string) => /^#[0-9a-f]{6}$/i.test(value ?? '')

function Logo({ own, usual }: { own?: string; usual?: string }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    if (own && canvas.current) void draw(own, canvas.current).catch(() => {})
  }, [own])
  if (own) return <canvas ref={canvas} />
  return usual ? <img src={`/theme/${usual}`} alt="" /> : null
}

/** A small window of the app with the chosen look. Nothing in it can be pressed. */
export function Preview({ setup, advice, mode }: { setup: ThemeSetup; advice: Advice; mode: 'light' | 'dark' }) {
  const { t } = useText()
  const w = useWords()
  const { usual } = advice
  const within = (n: number | undefined, least: number, most: number) => (n !== undefined && n >= least && n <= most ? n : undefined)
  const now = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--text-size')) || usual.textSize
  const style: Record<string, string | number> = {
    colorScheme: mode,
    '--font': advice.font,
    '--corner': `${within(setup.corner, 0, 24) ?? usual.corner}px`,
    zoom: (within(setup.textSize, 80, 150) ?? usual.textSize) / now,
  }
  for (const [name, value] of Object.entries(usual[mode])) {
    const own = setup[mode]?.[name]
    style[`--${name}`] = isColour(own) ? own! : value
  }
  return (
    <div className="frame look-preview" inert style={style as CSSProperties} data-navigation={setup.navigation ?? usual.navigation} data-density={setup.density ?? usual.density}>
      <p className="practice">{w('practice')}</p>
      <div className="bar">
        <span className="brand"><Logo own={setup.logo} usual={usual.logo} /><bdi>{setup.name || usual.name || t('app')}</bdi></span>
      </div>
      <div className="places"><ul><li><a aria-current="page">{t('patients.title')}</a></li><li><a>{t('settings.title')}</a></li></ul></div>
      <div className="look-main content">
        <p>{w('previewText')} <a className="look-link">{w('previewLink')}</a></p>
        <div className="panel">
          <div className="panel-head"><h3>{w('surface')}</h3></div>
          <table className="table">
            <tbody>
              <tr><td>{w('previewMuted')}</td><td><Status>{w('previewMuted')}</Status></td></tr>
              <tr className="look-chosen"><td>{w('previewChosen')}</td><td><Status kind="ok">{w('previewOk')}</Status></td></tr>
              <tr><td>{w('text')}</td><td><Status kind="warn">{w('previewWarn')}</Status></td></tr>
              <tr><td>{w('text')}</td><td><Status kind="bad">{w('previewBad')}</Status></td></tr>
            </tbody>
          </table>
        </div>
        <div className="field"><input readOnly value={w('previewField')} /></div>
        <div className="actions"><span className="button main">{w('previewButton')}</span><span className="button other">{w('previewOther')}</span></div>
      </div>
    </div>
  )
}
