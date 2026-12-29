import { Button, call, LanguageChoice, Link, Problem, ProblemNotice, Title, usePath, useText, whenLoginNeeded } from '@openfmr/kit'
import { useCallback, useEffect, useState } from 'react'
import { Login } from './Login'
import { Patients } from './patients/Patients'

type Session = { loggedIn: boolean; login: string; userName?: string }

export function App() {
  const { t, language } = useText()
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
  useEffect(() => void (document.title = t('app')), [t, language])

  async function logout() {
    try {
      await call('DELETE', '/api/session')
      setEnded(false)
      setSession((s) => s && { ...s, loggedIn: false })
    } catch (e) {
      setError(e)
    }
  }

  return (
    <>
      <a className="skip" href="#content">{t('skip')}</a>
      <p className="practice">{t('practiceOnly')}</p>
      <header className="top">
        <Link className="home" href="/">{t('app')}</Link>
        <LanguageChoice />
        {session?.loggedIn && <Button kind="other" onClick={logout}>{t('logout')}</Button>}
      </header>
      <main id="content" tabIndex={-1}>
        {error !== undefined && <ProblemNotice error={error} retry={load} />}
        {session && !session.loggedIn && (
          <>
            {ended && <ProblemNotice error={new Problem('login_needed')} />}
            <Login onDone={() => { setEnded(false); void load() }} />
          </>
        )}
        {session?.loggedIn && <Screen />}
      </main>
    </>
  )
}

// One line for each screen. Each area keeps its screens in a folder of its own.
function Screen() {
  const path = usePath()
  if (path === '/') return <Patients />
  return <NotFound />
}

function NotFound() {
  const { t } = useText()
  return (
    <>
      <Title>{t('notFound.title')}</Title>
      <p><Link href="/">{t('notFound.back')}</Link></p>
    </>
  )
}
