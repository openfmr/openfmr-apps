import { Button, call, Problem, ProblemNotice, Title, useText } from '@openfmr/kit'
import { useState } from 'react'

export function Login({ ended, onDone }: { ended: boolean; onDone: () => void }) {
  const { t } = useText()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()

  async function start() {
    setBusy(true)
    setError(undefined)
    try {
      await call('POST', '/api/login/practice')
      onDone()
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
          {ended && error === undefined && <ProblemNotice error={new Problem('login_needed')} />}
          <p>{t('login.practice')}</p>
          {error !== undefined && <ProblemNotice error={error} />}
          <Button busy={busy} onClick={start}>{t('login.start')}</Button>
        </div>
      </div>
    </div>
  )
}
