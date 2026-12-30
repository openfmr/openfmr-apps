import { Boundary, call, Frame, Link, mayLeave, Page, personLeft, ProblemNotice, usePath, useText, whenLoginNeeded } from '@openfmr/kit'
import { useCallback, useEffect, useRef, useState } from 'react'
import { appointmentScreen, maySeeAppointments } from './appointments'
import { Dashboard } from './dashboard/Dashboard'
import { LoggedIn, Login } from './Login'
import { Settings } from './Settings'
import { patientScreen } from './patients'
import { MyRole, roleOf, type Role } from './roles'
import { maySetUp, Setups, setupScreen } from './setup'
import { staffScreen } from './staff'
import { ThemeInUse } from './theme/ThemeInUse'
import { hasUnsavedVisits, visitScreen } from './visits'

type Session = { loggedIn: boolean; login: string; userName?: string; rights?: string; roles?: string[]; /** Always the same for the same person, unlike a name. */ person?: string; /** For the administrator, if the login belongs to nobody who works here. */ loginCode?: string }

export function App() {
  const { t } = useText()
  const [session, setSession] = useState<Session>()
  const [error, setError] = useState<unknown>()
  const [retry, setRetry] = useState<'load' | 'logout'>('load')
  const [ended, setEnded] = useState(false) // the login ran out; the open screen waits, hidden
  const [person, setPerson] = useState(0)
  const user = useRef<string>(undefined)

  const load = useCallback(async () => {
    setError(undefined)
    setRetry('load')
    try {
      const next = await call<Session>('GET', '/api/session')
      setSession(next)
      if (!next.loggedIn) return
      // What someone typed waits for them, but never for anybody else.
      if (user.current !== undefined && user.current !== (next.person ?? '')) {
        personLeft()
        setPerson((n) => n + 1)
      }
      user.current = next.person ?? ''
      setEnded(false)
      document.getElementById('content')?.focus()
    } catch (e) {
      setError(e)
    }
  }, [])

  useEffect(() => {
    whenLoginNeeded(() => {
      setEnded(user.current !== undefined)
      setSession((s) => s && { ...s, loggedIn: false })
    })
    void load()
  }, [load])

  async function logout() {
    if (!mayLeave() || (hasUnsavedVisits() && !confirm(t('logoutUnsaved')))) return
    try {
      await call('DELETE', '/api/session')
      personLeft()
      user.current = undefined // nothing waits after a logout, even if an old answer comes late
      setEnded(false)
      setSession((s) => s && { ...s, loggedIn: false })
      setError(undefined)
    } catch (e) {
      setRetry('logout') // still logged in, so say so and offer to try that again
      setError(e)
    }
  }

  const path = usePath()
  if (path === '/login/done') return <Frame places={[]}><LoggedIn /></Frame>
  const failed = /^\/login\/(failed|unreachable)$/.exec(path)?.[1]
  const loggedIn = session?.loggedIn
  const places = [
    { href: '/', label: t('patients.title'), holds: (path: string) => path === '/' || /^\/(patients|visits)\//.test(path) },
    ...(maySeeAppointments(session?.rights) ? [{ href: '/appointments', label: t('appointments.title'), holds: (path: string) => path.startsWith('/appointments') }] : []),
    ...(maySetUp(session?.rights) ? [{ href: '/setup', label: t('setup.title'), holds: (path: string) => path === '/setup' || path.startsWith('/setup/') }] : []),
    { href: '/settings', label: t('settings.title') },
  ]
  return (
    <Frame places={loggedIn ? places : []} onLogout={loggedIn ? logout : undefined} userName={loggedIn ? session.userName : undefined}>
      {error !== undefined && <div className="content">{retry === 'logout' && <p>{t('logoutFailed')}</p>}<ProblemNotice error={error} retry={retry === 'logout' ? logout : load} /></div>}
      {session && !loggedIn && <Login kind={session.login} ended={ended} failed={failed && `login_${failed}`} onDone={load} />}
      {loggedIn && session.loginCode && <div className="content"><p className="notice" role="status">{t('login.unlinked', { code: session.loginCode })}</p></div>}
      {(loggedIn || ended) && <div key={person} hidden={!loggedIn}><Screen role={roleOf(session?.roles?.[0])} rights={session?.rights} /></div>}
    </Frame>
  )
}

// Each area chooses among its own screens, in the index.tsx of its folder. The key makes
// every address start afresh, so that nothing typed for one patient shows up for another.
function Screen({ role, rights }: { role: Role; rights?: string }) {
  const path = usePath()
  return <MyRole value={role}><Setups path={path}><ThemeInUse /><Boundary key={path}>{path === '/settings' ? <Settings /> : path === '/' ? <Dashboard role={role} rights={rights} /> : <Area path={path} rights={rights} />}</Boundary></Setups></MyRole>
}

function Area({ path, rights }: { path: string; rights?: string }) {
  return patientScreen(path) ?? visitScreen(path) ?? appointmentScreen(path, rights) ?? staffScreen(path) ?? setupScreen(path) ?? <NotFound />
}

function NotFound() {
  const { t } = useText()
  return <Page title={t('notFound.title')} tab={t('notFound.title')}><p><Link href="/">{t('notFound.back')}</Link></p></Page>
}
