import { Boundary, Button, call, Frame, later, Link, match, mayLeave, Page, personLeft, ProblemNotice, Title, usePath, useTab, useText, whenLoginNeeded } from '@openfmr/kit'
import { useCallback, useEffect, useState } from 'react'
import { Catalogue } from './Catalogue'
import { Item } from './Item'
import { Who, useWork, type Session } from './shared'

const Checkout = later<{ id: string }>(() => import('./Checkout'))
const Contribute = later(() => import('./Contribute'))
const Admin = later(() => import('./Admin'))
const Review = later<{ id: string; number: string }>(() => import('./Review'))

export function App() {
  const { t } = useText()
  const [session, setSession] = useState<Session>()
  const [error, setError] = useState<unknown>()
  const load = useCallback(async () => {
    setError(undefined)
    try {
      setSession(await call<Session>('GET', '/api/session'))
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => {
    whenLoginNeeded(() => setSession((s) => s && { ...s, loggedIn: false }))
    void load()
  }, [load])
  async function logout() {
    if (!mayLeave()) return
    try {
      await call('DELETE', '/api/session')
      personLeft()
      await load()
    } catch (e) {
      setError(e)
    }
  }
  const path = usePath()
  const isAdmin = session?.roles?.includes('marketplace')
  const places = [
    { href: '/', label: t('list.title'), holds: (p: string) => p === '/' || p.startsWith('/items/') },
    { href: '/contribute', label: t('contribute.title') },
    ...(isAdmin ? [{ href: '/admin', label: t('admin.title'), holds: (p: string) => p.startsWith('/admin') }] : []),
    ...(session && !session.loggedIn ? [{ href: '/login', label: t('login.title') }] : []),
  ]
  return (
    <Frame places={places} practice={session?.login !== 'oidc' || !!session.trial} onLogout={session?.loggedIn ? logout : undefined} userName={session?.loggedIn ? session.userName : undefined}>
      {error !== undefined && <div className="content"><ProblemNotice error={error} retry={load} /></div>}
      {session && <Who value={session}><Boundary key={path + session.loggedIn}><Screen path={path} session={session} onLogin={load} /></Boundary></Who>}
    </Frame>
  )
}

function Screen({ path, session, onLogin }: { path: string; session: Session; onLogin: () => Promise<void> }) {
  const { t } = useText()
  const item = match('/items/:id', path)
  if (path === '/') return <Catalogue />
  if (item) return <Item id={item.id!} />
  const checkout = match('/checkout/:id', path)
  if (checkout) return <Checkout id={checkout.id!} />
  const review = match('/admin/:id/:number', path)
  const own = path === '/contribute' ? <Contribute /> : path === '/admin' ? <Admin /> : review && <Review id={review.id!} number={review.number!} />
  if (/^\/login(\/|$)/.test(path) || (own && !session.loggedIn)) return session.loggedIn ? <Catalogue /> : <Login kind={session.login} to={own ? path.slice(1) : ''} failed={path.startsWith('/login/')} onDone={onLogin} />
  return own || <Page title={t('notFound.title')} tab={t('notFound.title')}><p><Link href="/">{t('back')}</Link></p></Page>
}

function Login({ kind, to, failed, onDone }: { kind: string; to: string; failed: boolean; onDone: () => Promise<void> }) {
  const { t } = useText()
  const { busy, error, work } = useWork()
  useTab(t('login.title'))
  return (
    <div className="content">
      <div className="panel login"><div className="panel-body">
        <Title>{t('login.title')}</Title>
        {failed && <p role="alert" className="mistake">{t('problem.login_failed')}</p>}
        {error !== undefined && <ProblemNotice error={error} />}
        <p>{t(kind === 'practice' ? 'login.practice' : 'login.own')}</p>
        {kind === 'practice'
          ? ['contributor', 'second', 'admin'].map((as) => <Button key={as} kind="other" busy={busy} onClick={() => work(async () => { await call('POST', '/api/login/practice', { as }); await onDone() })}>{t(`login.${as}`)}</Button>)
          : <a className="button main" href={`/api/login/start${to && `?to=${encodeURIComponent(to)}`}`}>{t('login.title')}</a>}
      </div></div>
    </div>
  )
}
