import { Button, call, Field, formatDateTime, LongField, Page, Panel, ProblemNotice, readSetupFile, Status, toTop, useMistakes, useText, type SetupFile } from '@openfmr/kit'
import { useEffect, useId, useRef, useState } from 'react'
import { kinds, readAmount, useLoaded, useMoney, useWork } from './shared'

type Me = { contributor: { name: string; about: string; contact: string } | null; share: number; currency: string; releases: string[]; /** That the login server checked, or empty. */ email: string; /** Whether results also come by email. */ mails: boolean }
type Test = { state: 'queued' | 'passed' | 'failed'; from: string; to: string; results: { version: string; wrong: string[] }[] }
type Version = { number: number; label: string; from: string; to: string; name: string; summary: string; about: string; notes: string; price: number; state: 'testing' | 'failed' | 'waiting' | 'approved' | 'refused' | 'withdrawn'; why?: string; sent: string; test?: Test }
type Own = { id: string; kind: string; hidden?: 'contributor' | 'admin'; why?: string; taken: number; sold: number; earned: number; versions: Version[] }
type Mine = { items: Own[]; currency: string; account?: { earned: number; paid: number; owed: number } }

const looks = { testing: 'warn', failed: 'bad', waiting: 'warn', approved: 'ok', refused: 'bad', withdrawn: 'plain' } as const

export default function Contribute() {
  const { t } = useText()
  const me = useLoaded<Me>('/api/market/me')
  const values = { share: me.data?.share ?? 0, incentive: 100 - (me.data?.share ?? 0) }
  return (
    <Page title={t('contribute.title')} tab={t('contribute.title')}>
      {me.instead}
      {me.data && !me.data.contributor && <><p>{t('contribute.how')}</p><p>{t('contribute.money', values)}</p></>}
      {me.data?.contributor && <Items me={me.data} />}
      {me.data && <Profile me={me.data} onSaved={me.setData} />}
    </Page>
  )
}

function Profile({ me, onSaved }: { me: Me; onSaved: (me: Me) => void }) {
  const { t } = useText()
  const before = me.contributor
  const [name, setName] = useState(before?.name ?? '')
  const [about, setAbout] = useState(before?.about ?? '')
  const [contact, setContact] = useState(me.email || before?.contact || '')
  const [agreed, setAgreed] = useState(!!before)
  const [saved, setSaved] = useState(false)
  const { busy, error, work } = useWork()
  const mistake = useMistakes(error)
  return (
    <Panel title={t(before ? 'contribute.profile' : 'contribute.register')}>
      <form className="form" onSubmit={(e) => { e.preventDefault(); void work(async () => { setSaved(false); onSaved(await call<Me>('PUT', '/api/market/me', { name, about, contact, agreed })); setSaved(true) }) }}>
        {error !== undefined && <ProblemNotice error={error} />}
        <Field label={t('contribute.name')} hint={t('contribute.nameHint')} value={name} error={mistake('contributorName') ?? mistake('nameTaken')} onChange={(e) => setName(e.target.value)} />
        <Field label={t('contribute.contact')} hint={t(me.email ? 'contribute.contactFixed' : 'contribute.contactHint')} readOnly={!!me.email} type="email" autoComplete="email" value={contact} error={mistake('contactUnconfirmed') ?? mistake('contact')} onChange={(e) => setContact(e.target.value)} />
        <div className="wide"><LongField label={t('contribute.about')} hint={t('contribute.nameHint')} rows={3} value={about} error={mistake('contributorAbout')} onChange={(e) => setAbout(e.target.value)} /></div>
        {!before && <div className="wide field options"><label><input type="checkbox" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} /> {t('contribute.agree')}</label>{mistake('agreed') && <p className="mistake">{mistake('agreed')}</p>}</div>}
        <div className="actions"><Button type="submit" busy={busy}>{t(before ? 'contribute.save' : 'contribute.register')}</Button><span role="status">{saved && t('contribute.saved')}</span></div>
      </form>
    </Panel>
  )
}

function Items({ me }: { me: Me }) {
  const { t, language } = useText()
  const money = useMoney()
  const { data, load, instead } = useLoaded<Mine>('/api/market/mine')
  const [sending, setSending] = useState<Own | 'new'>()
  const [sent, setSent] = useState(false)
  const { busy, error, work } = useWork()
  // Tests run by themselves, one after the other. The page shows the result without a press.
  const testing = data?.items.some((i) => i.versions.some((v) => v.state === 'testing' || v.state === 'approved' && v.test?.state === 'queued'))
  const latest = useRef(load)
  latest.current = load
  useEffect(() => {
    if (!testing) return
    const timer = setInterval(() => void latest.current(), 5000)
    return () => clearInterval(timer)
  }, [testing])
  const change = (id: string, what: string) => work(async () => { await call('POST', `/api/market/mine/${id}/${what}`); await load() })
  return (
    <>
      {error !== undefined && <ProblemNotice error={error} />}
      <p role="status">{sent && <>{t('contribute.sent')} {t(me.mails ? 'contribute.mail' : 'contribute.noMail', { contact: me.contributor!.contact })}</>}</p>
      {data?.account && (
        <Panel title={t('contribute.account')}>
          <p>{t('contribute.money', { share: me.share, incentive: 100 - me.share })}</p>
          <dl className="facts">
            <div><dt>{t('contribute.earned')}</dt><dd>{money(data.account.earned, data.currency)}</dd></div>
            <div><dt>{t('contribute.accountPaid')}</dt><dd>{money(data.account.paid, data.currency)}</dd></div>
            <div><dt>{t('contribute.accountOwed')}</dt><dd>{money(data.account.owed, data.currency)}</dd></div>
          </dl>
        </Panel>
      )}
      {sending && <Send key={sending === 'new' ? 'new' : sending.id} item={sending === 'new' ? undefined : sending} me={me} onClose={() => setSending(undefined)}
        onSent={() => { setSending(undefined); setSent(true); toTop(); void load() }} />}
      <Panel title={t('contribute.items')} actions={!sending && <Button onClick={() => { setSending('new'); setSent(false) }}>{t('contribute.new')}</Button>}>
        {instead}
        {data && data.items.length === 0 && <p>{t('contribute.none')}</p>}
        {data && data.items.length > 0 && (
          <div className="wide-table" tabIndex={0} role="region" aria-label={t('contribute.items')}>
            <table className="table">
              <thead><tr><th scope="col">{t('item.name')}</th><th scope="col">{t('mine.state')}</th><th scope="col" className="number">{t('item.taken')}</th><th scope="col" className="number">{t('contribute.sold')}</th><th scope="col" className="number">{t('contribute.earned')}</th><th scope="col"><span className="hidden">{t('contribute.update')}</span></th></tr></thead>
              <tbody>
                {data.items.map((i) => {
                  const newest = i.versions[0]!
                  const live = i.versions.find((v) => v.state === 'approved')
                  return (
                    <tr key={i.id}>
                      <td><b><bdi>{(live ?? newest).name}</bdi></b><p className="hint">{t(`kind.${i.kind}`)} · {money((live ?? newest).price, data.currency, true)}</p></td>
                      <td>
                        {i.hidden === 'admin' ? <p><Status kind="bad">{t('state.takenDown')}</Status> <bdi>{i.why}</bdi></p> : i.hidden ? <p><Status>{t('state.hidden')}</Status></p>
                          : [newest, ...(live && live !== newest ? [live] : [])].map((v) => (
                            <p key={v.number}>{t('state.line', { number: v.label })}<Status kind={looks[v.state]}>{t(`state.${v.state}`)}</Status>{v.why && <> <bdi className="lines">{v.why}</bdi></>} <span className="hint">{formatDateTime(v.sent, language)}</span>{v.state === 'failed' && v.test && <Wrong test={v.test} />}</p>
                          ))}
                        {live && !i.hidden && <Works item={i} live={live} releases={me.releases} onDone={load} />}
                      </td>
                      <td className="number">{i.taken}</td>
                      <td className="number">{i.sold}</td>
                      <td className="number">{money(i.earned, data.currency)}</td>
                      <td>{i.hidden !== 'admin' && (
                        <div className="actions">
                          <Button kind="other" onClick={() => { setSending(i); setSent(false); toTop() }}>{t('contribute.update')}</Button>
                          {newest.state === 'waiting' || newest.state === 'testing' ? <Button kind="other" busy={busy} onClick={() => change(i.id, 'withdraw')}>{t('contribute.withdraw')}</Button>
                            : i.hidden ? <Button kind="other" busy={busy} onClick={() => change(i.id, 'show')}>{t('contribute.show')}</Button>
                            : live && <Button kind="other" busy={busy} onClick={() => change(i.id, 'withdraw')}>{t('contribute.hide')}</Button>}
                        </div>
                      )}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </>
  )
}

function Send({ item, me, onSent, onClose }: { item?: Own; me: Me; onSent: () => void; onClose: () => void }) {
  const { t } = useText()
  const money = useMoney()
  const before = item?.versions[0]
  const [file, setFile] = useState<SetupFile | 'broken'>()
  const [name, setName] = useState(before?.name ?? '')
  const [summary, setSummary] = useState(before?.summary ?? '')
  const [about, setAbout] = useState(before?.about ?? '')
  const [notes, setNotes] = useState('')
  const last = before?.number ?? 0
  const [label, setLabel] = useState(before ? '' : '1.0')
  const [build, setBuild] = useState(String(last + 1))
  const newest = me.releases.at(-1)!
  const [from, setFrom] = useState(before?.from ?? newest)
  const [to, setTo] = useState(newest)
  const [price, setPrice] = useState(before ? String(before.price / 100) : '0')
  const { busy, error, work } = useWork()
  const mistake = useMistakes(error)
  const latest = useRef(0)
  const amount = readAmount(price)
  async function choose(chosen?: File) {
    const turn = ++latest.current
    if (!chosen) return setFile(undefined)
    const read = await readSetupFile(chosen)
    if (turn === latest.current) setFile(read && (kinds as readonly string[]).includes(read.kind) ? read : 'broken')
  }
  const good = file && file !== 'broken' ? file : undefined
  const send = () => work(async () => {
    await call('POST', `/api/market/mine${item ? `/${item.id}` : ''}`, { kind: good?.kind ?? '', name, summary, about, notes, label, build: /^\d{1,10}$/.test(build) ? Number(build) : 0, from, to, price: Number.isNaN(amount) ? -1 : amount, setup: good?.setup ?? null })
    onSent()
  })
  return (
    <Panel title={item ? t('contribute.newVersion', { name: before!.name }) : t('contribute.new')}>
      <form className="form" onSubmit={(e) => { e.preventDefault(); void send() }}>
        {error !== undefined && <ProblemNotice error={error} />}
        <div className="wide">
          <Field label={t('contribute.file')} hint={t('contribute.fileHint')} type="file" accept=".json,application/json" onChange={(e) => void choose(e.target.files?.[0])}
            error={file === 'broken' ? t('field.file') : mistake('fileOwn') ?? mistake('fileKind') ?? mistake('file')} />
          <p role="status">{good && t('contribute.fileIs', { kind: t(`kind.${good.kind}`) })}</p>
        </div>
        <Span releases={me.releases} from={from} to={to} onFrom={setFrom} onTo={setTo} error={mistake('works')} />
        <p className="wide hint">{t('contribute.testAbout')}</p>
        <Field label={t('contribute.label')} hint={t('contribute.labelHint')} value={label} error={mistake('label')} onChange={(e) => setLabel(e.target.value)} />
        <Field label={t('contribute.build')} hint={last ? t('contribute.buildHint', { last }) : t('contribute.buildFirst')} inputMode="numeric" value={build} error={mistake('build')} onChange={(e) => setBuild(e.target.value)} />
        <div className="wide"><LongField label={t('contribute.notes')} hint={t('contribute.notesHint')} rows={3} value={notes} error={mistake('notes')} onChange={(e) => setNotes(e.target.value)} /></div>
        <Field label={t('contribute.itemName')} value={name} error={mistake('itemName')} onChange={(e) => setName(e.target.value)} />
        <Field label={t('contribute.price', { currency: me.currency })} hint={t('contribute.priceHint')} inputMode="decimal" value={price} error={mistake('price')} onChange={(e) => setPrice(e.target.value)} />
        <div className="wide"><Field label={t('contribute.summary')} value={summary} error={mistake('summary')} onChange={(e) => setSummary(e.target.value)} /></div>
        <div className="wide"><LongField label={t('contribute.itemAbout')} hint={t('contribute.itemAboutHint')} value={about} error={mistake('about')} onChange={(e) => setAbout(e.target.value)} /></div>
        {amount > 0 && <p className="wide">{t('contribute.youGet', { amount: money(amount - Math.floor((amount * me.share) / 100), me.currency) })}</p>}
        <div className="actions"><Button type="submit" busy={busy}>{t('contribute.send')}</Button><Button kind="other" onClick={onClose}>{t('cancel')}</Button></div>
      </form>
    </Panel>
  )
}

function Span({ releases, from, to, onFrom, onTo, error }: { releases: string[]; from: string; to: string; onFrom: (v: string) => void; onTo: (v: string) => void; error?: string }) {
  const { t } = useText()
  const id = useId()
  const choice = (name: 'from' | 'to', value: string, onChange: (v: string) => void) => (
    <div className="field">
      <label htmlFor={`${id}-${name}`}>{t(`contribute.${name}`)}</label>
      <select id={`${id}-${name}`} value={value} aria-describedby={error ? `${id}-wrong` : undefined} aria-invalid={error ? true : undefined} onChange={(e) => onChange(e.target.value)}>
        {!releases.includes(value) && <option>{value}</option>}
        {releases.map((v) => <option key={v}>{v}</option>)}
      </select>
      {name === 'from' && error && <p id={`${id}-wrong`} className="mistake">{error}</p>}
    </div>
  )
  return <>{choice('from', from, onFrom)}{choice('to', to, onTo)}</>
}

/** What did not work, for each version of OpenFMR. */
function Wrong({ test }: { test: Test }) {
  const { t } = useText()
  return <>{test.results.filter((r) => r.wrong.length).map((r) => <span className="line" key={r.version}>OpenFMR {r.version}: {t('contribute.fitsNot', { wrong: r.wrong.join(', ') })}</span>)}</>
}

/** With which versions of OpenFMR the offered build works. A new one can be added without a new build. */
function Works({ item, live, releases, onDone }: { item: Own; live: Version; releases: string[]; onDone: () => Promise<void> }) {
  const { t } = useText()
  const newest = releases.at(-1)!
  const [open, setOpen] = useState(false)
  const [from, setFrom] = useState(live.from)
  const [to, setTo] = useState(newest)
  const { busy, error, work } = useWork()
  const mistake = useMistakes(error)
  const test = live.test
  const other = test && (test.from !== live.from || test.to !== live.to)
  return (
    <>
      <p className="hint">{t('contribute.works', { from: live.from, to: live.to })} {live.to !== newest && <b>{t('contribute.newest', { version: newest })}</b>}</p>
      {other && test.state === 'queued' && <p className="hint">{t('contribute.spanTesting', { from: test.from, to: test.to })}</p>}
      {other && test.state === 'failed' && <p className="mistake">{t('contribute.spanFailed', { from: test.from, to: test.to })}<Wrong test={test} /></p>}
      {!open ? releases.length > 1 && <Button kind="other" onClick={() => setOpen(true)}>{t('contribute.change')}</Button> : (
        <form className="form" onSubmit={(e) => { e.preventDefault(); void work(async () => { await call('POST', `/api/market/mine/${item.id}/works`, { from, to }); await onDone(); setOpen(false) }) }}>
          {error !== undefined && <ProblemNotice error={error} />}
          <Span releases={releases} from={from} to={to} onFrom={setFrom} onTo={setTo} error={mistake('works')} />
          <p className="wide hint">{t('contribute.changeAbout')}</p>
          <div className="actions"><Button type="submit" busy={busy}>{t('contribute.save')}</Button><Button kind="other" onClick={() => setOpen(false)}>{t('cancel')}</Button></div>
        </form>
      )}
    </>
  )
}
