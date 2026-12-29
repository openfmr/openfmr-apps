import { Button, call, ProblemNotice, Title, useText } from '@openfmr/kit'
import { useState } from 'react'

export function Login({ onDone }: { onDone: () => void }) {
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
    <>
      <Title>{t('login.title')}</Title>
      <p>{t('login.practice')}</p>
      {error !== undefined && <ProblemNotice error={error} />}
      <p><Button busy={busy} onClick={start}>{t('login.start')}</Button></p>
    </>
  )
}
