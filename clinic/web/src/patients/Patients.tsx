import { Button, call, Field, formatDate, ProblemNotice, Title, useText } from '@openfmr/kit'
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
    <>
      <Title>{t('patients.title')}</Title>
      <Field label={t('patients.find')} hint={t('patients.hint')} type="search" autoComplete="off" maxLength={200} value={text} onChange={(e) => setText(e.target.value)} />
      {error !== undefined && <ProblemNotice error={error} retry={() => setAgain(again + 1)} />}
      {!error && (
        <div role="status">
          {!found && <p>{t('loading')}</p>}
          {empty && (found.text.trim()
            ? <><p className="empty">{t('patients.noneFound')}</p><p>{t('patients.noneFoundHelp')}</p></>
            : <p className="empty">{t('patients.none')}</p>)}
        </div>
      )}
      {!error && found && !empty && (
        <>
          <ul className="people" aria-label={t('patients.list')}>
            {found.patients.map((p) => (
              <li key={p.id}>
                <span className="name"><bdi>{p.name || t('patients.noName')}</bdi></span>
                <span className="about">
                  {[p.birthDate && t('patients.born', { date: formatDate(p.birthDate, language) }), p.gender && t(`gender.${p.gender}`)].filter(Boolean).join(' · ')}
                </span>
              </li>
            ))}
          </ul>
          {found.cursor && <p><Button kind="other" busy={adding} onClick={more}>{t('patients.more')}</Button></p>}
        </>
      )}
    </>
  )
}
