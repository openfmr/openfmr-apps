import { Button, Field, go, Link, Page, Panel, Problem, ProblemNotice, useMistakes, useText, useUnsaved } from '@openfmr/kit'
import { useRef, useState } from 'react'
import { save, usePeople, type Member } from './people'
import './text'

const list = '/setup/staff'

/** Adds or changes somebody who works here. */
export default function EditPerson({ id }: { id?: string }) {
  const { t } = useText()
  const { people, error, again } = usePeople()
  const person = id ? people?.find((p) => p.id === id) : undefined
  const title = t(id ? 'staff.change' : 'staff.add')
  return (
    <Page title={title} tab={title} back={{ href: list, label: t('staff.title') }}>
      {error !== undefined ? <ProblemNotice error={error} retry={again} />
        : !people ? <p role="status">{t('loading')}</p>
        : id && !person ? <p>{t('problem.not_found')}</p>
        : <Form key={person?.version} start={person} renew={again} />}
    </Page>
  )
}

function Form({ start, renew }: { start?: Member; renew: () => void }) {
  const { t } = useText()
  // The same id until it works, so that trying again never makes a second person.
  const [before] = useState<Member>(() => start ?? { id: crypto.randomUUID(), version: '', name: '', work: '', bookable: false, left: false, login: '' })
  const [typed, setTyped] = useState(before)
  const [error, setError] = useState<unknown>()
  const [asked, setAsked] = useState(false)
  const [busy, setBusy] = useState(false)
  const box = useRef<HTMLFormElement>(null)
  const mistake = useMistakes(error)
  const set = (change: Partial<Member>) => setTyped({ ...typed, ...change })
  useUnsaved((Object.keys(typed) as (keyof Member)[]).some((k) => typed[k] !== before[k]) && t('staff.leave'))

  async function send() {
    setAsked(true)
    setError(undefined)
    if (!typed.name.trim()) return box.current?.querySelector('input')?.focus()
    setBusy(true)
    try {
      await save(typed)
      go(list, { ask: false })
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }
  const text = (name: 'name' | 'work' | 'login', more = {}) => (
    <Field label={t(`staff.${name}`)} value={typed[name]} maxLength={200} autoComplete="off" readOnly={busy} error={mistake(name)} onChange={(e) => set({ [name]: e.target.value })} {...more} />
  )
  const check = (name: 'bookable' | 'left') => (
    <div className="field options"><label><input type="checkbox" checked={typed[name]} disabled={busy} onChange={(e) => set({ [name]: e.target.checked })} />{t(`staff.${name}`)}</label></div>
  )
  return (
    <Panel title={t('staff.person')}>
      <form ref={box} className="form" noValidate onSubmit={(e) => { e.preventDefault(); void send() }}>
        {text('name', { 'aria-required': true, ...(asked && !typed.name.trim() && { error: t('staff.nameNeeded') }) })}
        {text('work', { hint: t('staff.workHint') })}
        {text('login', { hint: t('staff.loginHint'), spellCheck: false })}
        {check('bookable')}
        {start && check('left')}
        {typed.left && <p className="hint wide">{t('staff.leftHint')}</p>}
        {error !== undefined && <ProblemNotice error={error} retry={error instanceof Problem && error.code === 'changed_by_someone_else' ? renew : undefined} />}
        <div className="actions">
          <Button type="submit" busy={busy}>{t('staff.save')}</Button>
          <Link className="button other" href={list}>{t('staff.cancel')}</Link>
        </div>
      </form>
    </Panel>
  )
}
