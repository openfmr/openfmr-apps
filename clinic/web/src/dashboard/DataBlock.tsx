import { call, formatDate, formatDateTime, Link, Panel, Problem, ProblemNotice, useText } from '@openfmr/kit'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { AppointmentsToday } from '../appointments/Today'
import { maySetUp } from '../setup'
import { VisitState } from '../visits/rows'

type Person = { id: string; name: string; birthDate?: string }
export type List<T> = { lines: T[]; more: boolean; total?: number }
type Visit = { id: string; patient: Person; started: string; finished: boolean; unclear?: boolean }
type Numbers = { numbers: { id: string; count?: number }[] }

export default function DataBlock({ id, rights }: { id: string; rights?: string }) {
  if (id === 'unfinished') return <Visits id={id} />
  if (id === 'today') return <Visits id={id} day />
  if (id === 'appointments') return <AppointmentsToday />
  if (id === 'recent') return <Recent />
  if (id === 'numbers') return <Numbers />
  if (id === 'shortcuts') return <Shortcuts rights={rights} />
  return null
}

/** Midnight to midnight where this browser is, with the offset that counts at each. */
function today() {
  const now = new Date()
  const midnight = (days: number) => {
    const at = new Date(now.getFullYear(), now.getMonth(), now.getDate() + days)
    const two = (n: number) => String(Math.trunc(Math.abs(n))).padStart(2, '0')
    const offset = -at.getTimezoneOffset()
    return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}:00${offset < 0 ? '-' : '+'}${two(offset / 60)}:${two(offset % 60)}`
  }
  return { from: midnight(0), to: midnight(1) }
}

const minute = 60_000
const longest = 12_000 // the server gives up earlier, unless the way there is broken

/** One block with a request and a time limit of its own. It asks again when someone comes back to this page. */
export function Loaded<A>({ id, day, ask, children }: { id: string; day?: boolean; /** If it is not one of the server's own blocks. Always the same function. */ ask?: (signal: AbortSignal) => Promise<A>; children: (answer: A) => ReactNode }) {
  const { t, language } = useText()
  const [found, setFound] = useState<{ answer: A; at: string }>()
  const [error, setError] = useState<unknown>()
  const [again, setAgain] = useState(0)
  const asked = useRef(0)
  const place = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const stop = new AbortController()
    const timer = setTimeout(() => {
      stop.abort()
      setError(new Problem('engine_unreachable'))
    }, longest)
    asked.current = Date.now()
    setError(undefined)
    ;(ask ? ask(stop.signal) : call<A>('POST', `/api/dashboard/${id}`, day ? today() : {}, stop.signal)).then(
      (answer) => stop.signal.aborted || setFound({ answer, at: new Date().toISOString() }),
      (e) => stop.signal.aborted || setError(e),
    ).finally(() => clearTimeout(timer))
    return () => {
      clearTimeout(timer)
      stop.abort()
    }
  }, [id, day, ask, again])
  // Not on a clock, because then a login would never end on a computer that nobody uses.
  useEffect(() => {
    const back = () => {
      if (document.visibilityState === 'visible' && Date.now() - asked.current > minute) setAgain((n) => n + 1)
    }
    document.addEventListener('visibilitychange', back)
    return () => document.removeEventListener('visibilitychange', back)
  }, [])
  function retry() {
    place.current?.focus() // the button goes away
    setAgain(again + 1)
  }
  // Loading is not announced: with several blocks it would drown the result of a search.
  // After a failure nothing old is shown, because it would look like the state of now.
  return (
    <Panel title={t(`dashboard.block.${id}`)}>
      <div className="dashboard-blocks" ref={place} tabIndex={-1}>{error instanceof Problem && error.code === 'not_allowed' ? <p>{t('dashboard.notAllowed')}</p>
        : error !== undefined ? <ProblemNotice error={error} retry={retry} />
          : !found ? <p>{t('loading')}</p>
            : <>{children(found.answer)}<p className="hint">{t('dashboard.asOf', { time: formatDateTime(found.at, language) })}</p></>}</div>
    </Panel>
  )
}

/** Says how much of the list is there, so that a part never looks like everything. */
export function Extent({ of: { lines, more, total } }: { of: List<unknown> }) {
  const { t } = useText()
  if (lines.length === 0) return <p>{t('dashboard.none')}</p>
  if (!more) return null
  return <p>{total === undefined ? t('dashboard.first', { count: lines.length }) : t('dashboard.firstOf', { count: lines.length, total })}</p>
}

/** The birth date stands below the name, because these tables are narrow. */
export function Name({ of, href }: { of: Person; href: string }) {
  const { t, language } = useText()
  return (
    <>
      <Link href={href}><bdi>{of.name || t('patients.noName')}</bdi></Link>
      {of.birthDate && <div className="hint"><span className="hidden">{t('patients.birthDate')}: </span>{formatDate(of.birthDate, language)}</div>}
    </>
  )
}

function Visits({ id, day }: { id: string; day?: boolean }) {
  const { t, language } = useText()
  return (
    <Loaded<List<Visit>> id={id} day={day}>
      {(list) => (
        <>
          <Extent of={list} />
          {list.lines.length > 0 && (
            <table className="table" aria-label={t(`dashboard.block.${id}`)}>
              <thead><tr><th scope="col">{t('patients.name')}</th><th scope="col">{t('visits.started')}</th>{day && <th scope="col">{t('visits.state')}</th>}</tr></thead>
              <tbody>
                {list.lines.map((v) => (
                  <tr key={v.id}>
                    <td><Name of={v.patient} href={`/visits/${v.id}`} /></td>
                    <td>{formatDateTime(v.started, language)}</td>
                    {day && <td><VisitState visit={v} /></td>}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
    </Loaded>
  )
}

function Recent() {
  const { t, language } = useText()
  return (
    <Loaded<List<Person & { changed: string }>> id="recent">
      {(list) => (
        <>
          <Extent of={list} />
          {list.lines.length > 0 && (
            <table className="table" aria-label={t('dashboard.block.recent')}>
              <thead><tr><th scope="col">{t('patients.name')}</th><th scope="col">{t('dashboard.changed')}</th></tr></thead>
              <tbody>
                {list.lines.map((p) => (
                  <tr key={p.id}>
                    <td><Name of={p} href={`/patients/${p.id}`} /></td>
                    <td>{formatDateTime(p.changed, language)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
    </Loaded>
  )
}

function Numbers() {
  const { t, language } = useText()
  return (
    <Loaded<Numbers> id="numbers" day>
      {({ numbers }) => (
        <dl className="facts">
          {numbers.map((n) => (
            <div key={n.id}><dt>{t(`dashboard.number.${n.id}`)}</dt><dd>{n.count === undefined ? t('dashboard.notCounted') : new Intl.NumberFormat(language).format(n.count)}</dd></div>
          ))}
        </dl>
      )}
    </Loaded>
  )
}

/** The places of this app that someone may use. If the rights are not known, all of them are offered. */
function Shortcuts({ rights }: { rights?: string }) {
  const { t } = useText()
  const register = !rights || /(^| )(system|user)\/(\*|Patient)\.(\*|write|c[ruds]*)( |$)/.test(rights)
  return (
    <Panel title={t('dashboard.block.shortcuts')}>
      <div className="actions">
        {register && <Link className="button other" href="/patients/new">{t('patients.new')}</Link>}
        {maySetUp(rights) && <Link className="button other" href="/setup">{t('setup.title')}</Link>}
        <Link className="button other" href="/settings">{t('settings.title')}</Link>
      </div>
    </Panel>
  )
}
