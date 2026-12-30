import { useEffect, type MouseEvent, type ReactNode } from 'react'
import { Button, LanguageChoice, Title } from './ui'
import { useText } from './i18n'
import { useLook } from './look'
import { Link, usePath } from './router'

export type Place = { href: string; label: string; /** Whether an address lies in this place. */ holds?: (path: string) => boolean }

// Without a new address, which would be one more step for Back.
function skip(e: MouseEvent) {
  e.preventDefault()
  document.getElementById('content')?.focus()
}

/** The window of an app: a bar with the clinic's name, the navigation, and the current screen. */
export function Frame({ places, onLogout, userName, practice = true, children }: { places: Place[]; onLogout?: () => void; userName?: string; /** Whether to say that this is a test version. */ practice?: boolean; children: ReactNode }) {
  const { t } = useText()
  const { look } = useLook()
  const path = usePath()
  return (
    <div className="frame" data-navigation={places.length ? look.navigation : 'none'}>
      <a className="skip" href="#content" onClick={skip}>{t('skip')}</a>
      {practice && <p className="practice">{t('practiceOnly')}</p>}
      <header className="bar">
        <Link className="brand" href="/">
          {look.logo && <img src={`/theme/${look.logo}`} alt="" />}
          <bdi>{look.name || t('app')}</bdi>
        </Link>
        {userName && <bdi className="user">{userName}</bdi>}
        <LanguageChoice />
        {onLogout && <Button kind="bar" onClick={onLogout}>{t('logout')}</Button>}
      </header>
      {places.length > 0 && (
        <nav className="places" aria-label={t('navigation')}>
          <ul>
            {places.map((p) => (
              <li key={p.href}><Link href={p.href} aria-current={(p.holds?.(path) ?? path === p.href) ? 'page' : undefined}>{p.label}</Link></li>
            ))}
          </ul>
        </nav>
      )}
      <main id="content" tabIndex={-1}>{children}</main>
    </div>
  )
}

/** Names the browser's tab after a screen. */
export function useTab(tab?: string) {
  const { t } = useText()
  const { look } = useLook()
  const app = look.name || t('app')
  useEffect(() => void (document.title = tab ? `${tab} – ${app}` : app), [tab, app])
}

/**
 * One screen: a toolbar with its title and buttons, then its content. `tab` is for the browser's
 * tab. Browsers remember it, so it is a fixed text and never holds a patient's name. With `staying`
 * the toolbar stays in sight on long pages; then call toTop() when a message appears above.
 */
export function Page({ title, tab, actions, back, staying, children }: { title: ReactNode; tab?: string; staying?: boolean; actions?: ReactNode; back?: { href: string; label: string }; children: ReactNode }) {
  useTab(tab)
  return (
    <>
      <div className={staying ? 'toolbar staying' : 'toolbar'}>
        <div className="where">
          {back && <Link href={back.href}>{back.label}</Link>}
          <Title>{title}</Title>
        </div>
        {actions && <div className="actions">{actions}</div>}
      </div>
      <div className="content">{children}</div>
    </>
  )
}

/** Shows the top of the screen, where messages appear. */
export const toTop = () => scrollTo(0, 0)

/** A section with a line around it. */
export function Panel({ title, actions, children }: { title: string; actions?: ReactNode; children: ReactNode }) {
  return (
    <section className="panel" aria-label={title}>
      <div className="panel-head">
        <h2>{title}</h2>
        {actions && <div className="actions">{actions}</div>}
      </div>
      <div className="panel-body">{children}</div>
    </section>
  )
}

/** A short state, such as "Saved" or "Not finished". The words carry it, never only the colour. */
export function Status({ kind = 'plain', children }: { kind?: 'ok' | 'warn' | 'bad' | 'plain'; children: ReactNode }) {
  return <span className={`status ${kind}`}>{children}</span>
}
