import { call, Frame, Link, Page, ProblemNotice, useLook, usePath, useText, whenLoginNeeded } from '@openfmr/kit'
import { Fragment, useCallback, useEffect, useState } from 'react'
import { Login } from './Login'
import { Settings } from './Settings'
import { patientScreen } from './patients'
import { visitScreen } from './visits'

type Session = { loggedIn: boolean; login: string; userName?: string }

export function App() {
  const { t, language } = useText()
  const { look } = useLook()
  const [session, setSession] = useState<Session>()
  const [error, setError] = useState<unknown>()
  const [ended, setEnded] = useState(false)

  const load = useCallback(async () => {
    setError(undefined)
    try {
      setSession(await call<Session>('GET', '/api/session'))
    } catch (e) {
      setError(e)
    }
  }, [])

  useEffect(() => {
    whenLoginNeeded(() => {
      setEnded(true)
      setSession((s) => s && { ...s, loggedIn: false })
    })
    void load()
  }, [load])
  useEffect(() => void (document.title = look.name || t('app')), [t, language, look.name])

  async function logout() {
    try {
      await call('DELETE', '/api/session')
      setEnded(false)
      setSession((s) => s && { ...s, loggedIn: false })
    } catch (e) {
      setError(e)
    }
  }

  const loggedIn = session?.loggedIn
  const places = [
    { href: '/', label: t('patients.title'), holds: (path: string) => path === '/' || /^\/(patients|visits)\//.test(path) },
    { href: '/settings', label: t('settings.title') },
  ]
  return (
    <Frame places={loggedIn ? places : []} onLogout={loggedIn ? logout : undefined} userName={session?.userName}>
      {error !== undefined && <div className="content"><ProblemNotice error={error} retry={load} /></div>}
      {session && !loggedIn && <Login ended={ended} onDone={() => { setEnded(false); void load() }} />}
      {loggedIn && <Screen />}
    </Frame>
  )
}

// Each area chooses among its own screens, in the index.tsx of its folder. The key makes
// every address start afresh, so that nothing typed for one patient shows up for another.
function Screen() {
  const path = usePath()
  return <Fragment key={path}>{path === '/settings' ? <Settings /> : patientScreen(path) ?? visitScreen(path) ?? <NotFound />}</Fragment>
}

function NotFound() {
  const { t } = useText()
  return <Page title={t('notFound.title')}><p><Link href="/">{t('notFound.back')}</Link></p></Page>
}
