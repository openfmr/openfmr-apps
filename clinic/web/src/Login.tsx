import { Button, call, Problem, ProblemNotice, Title, useTab, useText } from '@openfmr/kit'
import { useState } from 'react'

export function Login({ ended, onDone }: { ended: boolean; onDone: () => Promise<void> }) {
  const { t } = useText()
  useTab(t('login.title'))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()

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
          <p>{t('login.practice')}</p>
          {error !== undefined && <ProblemNotice error={error} />}
          <Button busy={busy} onClick={start}>{t('login.start')}</Button>
        </div>
      </div>
    </div>
  )
}
