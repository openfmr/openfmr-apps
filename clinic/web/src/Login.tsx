import { Button, call, Problem, ProblemNotice, Title, useTab, useText } from '@openfmr/kit'
import { useEffect, useState } from 'react'

// Tells the other tabs of this browser that somebody logged in. It carries nothing else.
const channel = 'openfmr-login'

export function Login({ kind, ended, failed, onDone }: { kind: string; ended: boolean; /** Why the login server sent the person back. */ failed?: string; onDone: () => Promise<void> }) {
  const { t } = useText()
  useTab(t('login.title'))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(() => failed && new Problem(failed))
  const practice = kind === 'practice'

  // What was typed is only in the memory of this page. So after a login ran out, the next one is in
  // another tab, and this page goes on when that is done.
  useEffect(() => {
    if (practice || !ended) return
    const look = () => void onDone()
    const news = new BroadcastChannel(channel)
    news.onmessage = look
    addEventListener('focus', look)
    return () => {
      news.close()
      removeEventListener('focus', look)
    }
  }, [practice, ended, onDone])

  async function start() {
    setBusy(true)
    setError(undefined)
    try {
      await call('POST', '/api/login/practice')
      await onDone()
      setBusy(false)
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }

  return (
    <div className="content">
      <div className="panel login">
        <div className="panel-body">
          <Title>{t('login.title')}</Title>
          {ended && error === undefined && <ProblemNotice error={new Problem('login_ended')} />}
          <p>{t(practice ? 'login.practice' : ended ? 'login.otherTab' : 'login.own')}</p>
          {error !== undefined && <ProblemNotice error={error} />}
          {practice ? <Button busy={busy} onClick={start}>{t('login.start')}</Button>
            : ended ? <a className="button main" href="/api/login/start?in=tab" target="_blank" rel="noreferrer">{t('login.title')}</a>
            : <a className="button main" href="/api/login/start">{t('login.title')}</a>}
        </div>
      </div>
    </div>
  )
}

/** The other tab, after the login. */
export function LoggedIn() {
  const { t } = useText()
  useTab(t('login.title'))
  useEffect(() => {
    const news = new BroadcastChannel(channel)
    news.postMessage('')
    news.close()
  }, [])
  return <div className="content"><div className="panel login"><div className="panel-body"><Title>{t('login.done')}</Title><p>{t('login.close')}</p></div></div></div>
}
