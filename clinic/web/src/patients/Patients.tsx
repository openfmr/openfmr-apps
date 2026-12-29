import { Button, call, Field, formatDate, Page, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'

type Patient = { id: string; name: string; birthDate?: string; gender?: string }
type Page = { patients: Patient[]; cursor?: string }

export function Patients() {
  const { t, language } = useText()
  const [text, setText] = useState('')
  const [found, setFound] = useState<Page & { text: string }>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  const [adding, setAdding] = useState(false)
  const newest = useRef('')
  newest.current = text

  // Wait until the typing pauses, and forget answers to older questions.
  useEffect(() => {
    const stop = new AbortController()
    const timer = setTimeout(async () => {
      try {
        const page = await call<Page>('POST', '/api/patients/search', { text }, stop.signal)
        setFound({ ...page, text })
        setError(undefined)
      } catch (e) {
        if (!stop.signal.aborted) setError(e)
      }
    }, text ? 250 : 0)
    return () => {
      clearTimeout(timer)
      stop.abort()
    }
  }, [text, again])

  async function more() {
    if (!found?.cursor) return
    setAdding(true)
    try {
      const page = await call<Page>('POST', '/api/patients/search', { text: found.text, cursor: found.cursor })
      if (newest.current === found.text) setFound({ ...page, text: found.text, patients: [...found.patients, ...page.patients] })
      setError(undefined)
    } catch (e) {
      setError(e)
    } finally {
      setAdding(false)
    }
  }

  const empty = found?.patients.length === 0
  return (
    <Page title={t('patients.title')}>
      <Field label={t('patients.find')} hint={t('patients.hint')} type="search" autoComplete="off" maxLength={200} value={text} onChange={(e) => setText(e.target.value)} />
      {error !== undefined && <ProblemNotice error={error} retry={() => setAgain(again + 1)} />}
      {!error && (
        <div role="status">
          {!found && <p>{t('loading')}</p>}
          {empty && (found.text.trim()
            ? <><p>{t('patients.noneFound')}</p><p>{t('patients.noneFoundHelp')}</p></>
            : <p>{t('patients.none')}</p>)}
        </div>
      )}
      {!error && found && !empty && (
        <>
          <table className="table" aria-label={t('patients.list')}>
            <thead><tr><th scope="col">{t('patients.name')}</th><th scope="col">{t('patients.birthDate')}</th><th scope="col">{t('patients.gender')}</th></tr></thead>
            <tbody>
              {found.patients.map((p) => (
                <tr key={p.id}>
                  <td><bdi>{p.name || t('patients.noName')}</bdi></td>
                  <td>{p.birthDate && formatDate(p.birthDate, language)}</td>
                  <td>{p.gender && t(`gender.${p.gender}`)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {found.cursor && <p><Button kind="other" busy={adding} onClick={more}>{t('patients.more')}</Button></p>}
        </>
      )}
    </Page>
  )
}
