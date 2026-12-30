import { Button, call, Field, formatDateTime, Link, Page, Panel, ProblemNotice, Status, useMistakes, useText } from '@openfmr/kit'
import { useState, type ReactNode } from 'react'
import { readAmount, useLoaded, useMoney, useWork } from './shared'

type Offered = { id: string; kind: string; name: string; price: number; by: string; taken: number; sold: number; hidden?: string; why?: string }
type Contributor = { id: number; name: string; contact: string; items: number; earned: number; paid: number; owed: number }
type Sale = { id: string; name: string; label: string; by: string; price: number; share: number; incentive: number; method: string; email: string; state: 'paid' | 'review' | 'refunded'; detail?: string; reference: string; started: string; settled?: string; delivered: boolean }
const looks = { paid: 'ok', review: 'warn', refunded: 'plain' } as const
type All = {
  waiting: { id: string; kind: string; number: number; name: string; price: number; by: string; sent: string }[]
  items: Offered[]; contributors: Contributor[]; sales: Sale[]
  log: { at: string; who: string; did: string; item?: string; words?: string }[]
  sums: { count: number; total: number; share: number; incentive: number; paid: number; review: number; testing: number }
  currency: string; sharePercent: number; selling: boolean
}

/** Reviews, sales, incentives and what happened, for the people behind the marketplace. */
export default function Admin() {
  const { t, language } = useText()
  const money = useMoney()
  const { data, setData, instead } = useLoaded<All>('/api/market/admin')
  const [open, setOpen] = useState('')
  if (!data) return <Page title={t('admin.title')} tab={t('admin.title')}>{instead}</Page>
  const { sums, currency } = data
  const done = (next: All) => { setData(next); setOpen('') }
  const table = (label: string, heads: ReactNode[], rows: ReactNode) => (
    <div className="wide-table" tabIndex={0} role="region" aria-label={label}><table className="table"><thead><tr>{heads}</tr></thead><tbody>{rows}</tbody></table></div>
  )
  const head = (key: string, number = false) => <th key={key} scope="col" className={number ? 'number' : undefined}>{t(key)}</th>
  const names = new Map([...data.waiting, ...data.items].map((i) => [i.id, i.name]))
  return (
    <Page title={t('admin.title')} tab={t('admin.title')}>
      {!data.selling && <p>{t('admin.off')}</p>}
      {sums.review > 0 && <p className="notice" role="status">{t('admin.look', { count: sums.review })}</p>}
      <Panel title={t('admin.waiting')}>
        {sums.testing > 0 && <p className="hint">{t('admin.testing', { count: sums.testing })}</p>}
        {data.waiting.length === 0 ? <p>{t('admin.noneWaiting')}</p> : table(t('admin.waiting'), [head('item.name'), head('item.by'), head('admin.sent'), head('item.price', true)], data.waiting.map((w) => (
          <tr key={w.id}>
            <td><Link href={`/admin/${w.id}/${w.number}`}><bdi>{w.name}</bdi></Link><p className="hint">{t(`kind.${w.kind}`)} · {t('item.version')} {w.number}</p></td>
            <td><bdi>{w.by}</bdi></td><td>{formatDateTime(w.sent, language)}</td><td className="number">{money(w.price, currency, true)}</td>
          </tr>
        )))}
      </Panel>
      <Panel title={t('admin.sums')}>
        <dl className="facts">
          <div><dt>{t('admin.count')}</dt><dd>{sums.count}</dd></div>
          <div><dt>{t('admin.total')}</dt><dd>{money(sums.total, currency)}</dd></div>
          <div><dt>{t('admin.share', { percent: data.sharePercent })}</dt><dd>{money(sums.share, currency)}</dd></div>
          <div><dt>{t('admin.incentive')}</dt><dd>{money(sums.incentive, currency)}</dd></div>
          <div><dt>{t('admin.paid')}</dt><dd>{money(sums.paid, currency)}</dd></div>
        </dl>
      </Panel>
      <Panel title={t('admin.sales')}>
        {data.sales.length === 0 ? <p>{t('admin.noSales')}</p> : table(t('admin.sales'), [head('item.name'), head('mine.date'), head('mine.state'), head('item.price', true), head('admin.incentive', true), <th key="x" scope="col"><span className="hidden">{t('admin.refund')}</span></th>], data.sales.flatMap((s) => [
          <tr key={s.id}>
            <td><bdi>{s.name}</bdi> {s.label}<p className="hint"><bdi>{s.by}</bdi> · {t(`pay.${s.method}`)}, {t('admin.reference')} <bdi>{s.reference}</bdi>{s.email && <> · {t('admin.buyer')} <bdi>{s.email}</bdi></>}</p></td>
            <td>{formatDateTime(s.settled || s.started, language)}</td>
            <td><Status kind={looks[s.state]}>{t(s.state === 'review' ? `admin.detail.${s.detail}` : `sale.${s.state}`)}</Status>{s.state === 'paid' && <p className="hint">{t(s.delivered ? 'admin.delivered' : 'admin.notDelivered')}</p>}</td>
            <td className="number">{money(s.price, currency)}</td><td className="number">{s.state === 'paid' ? money(s.incentive, currency) : ''}</td>
            <td>{s.state !== 'refunded' && <Button kind="other" aria-expanded={open === s.id} onClick={() => setOpen(open === s.id ? '' : s.id)}>{t('admin.refund')}</Button>}</td>
          </tr>,
          open === s.id && <tr key={`${s.id}-open`}><td colSpan={6}><Reason about={t('admin.refundAbout')} button={t('admin.refund')} onClose={() => setOpen('')} send={async (why) => done(await call<All>('POST', `/api/market/admin/sales/${s.id}/refund`, { why }))} /></td></tr>,
        ]))}
      </Panel>
      <Panel title={t('admin.contributors')}>
        {data.contributors.length === 0 ? <p>{t('list.empty')}</p> : table(t('admin.contributors'), [head('item.name'), head('contribute.earned', true), head('admin.paidOut', true), head('admin.owed', true), <th key="x" scope="col"><span className="hidden">{t('admin.payOut')}</span></th>], data.contributors.flatMap((c) => [
          <tr key={c.id}>
            <td><bdi>{c.name}</bdi><p className="hint"><bdi>{c.contact}</bdi></p></td>
            <td className="number">{money(c.earned, currency)}</td><td className="number">{money(c.paid, currency)}</td><td className="number">{money(c.owed, currency)}</td>
            <td>{c.owed > 0 && <Button kind="other" aria-expanded={open === `c${c.id}`} onClick={() => setOpen(open === `c${c.id}` ? '' : `c${c.id}`)}>{t('admin.payOut')}</Button>}</td>
          </tr>,
          open === `c${c.id}` && <tr key={`${c.id}-open`}><td colSpan={5}><PayOut to={c} currency={currency} onDone={done} onClose={() => setOpen('')} /></td></tr>,
        ]))}
      </Panel>
      <Panel title={t('admin.items')}>
        {data.items.length === 0 ? <p>{t('list.empty')}</p> : table(t('admin.items'), [head('item.name'), head('item.by'), head('mine.state'), head('item.taken', true), head('contribute.sold', true), head('item.price', true), <th key="x" scope="col"><span className="hidden">{t('admin.takeDown')}</span></th>], data.items.flatMap((i) => [
          <tr key={i.id}>
            <td><bdi>{i.name}</bdi><p className="hint">{t(`kind.${i.kind}`)}</p></td><td><bdi>{i.by}</bdi></td>
            <td><Status kind={i.hidden === 'admin' ? 'bad' : i.hidden ? 'plain' : 'ok'}>{t(i.hidden === 'admin' ? 'state.takenDown' : i.hidden ? 'state.hidden' : 'state.approved')}</Status> <bdi>{i.why}</bdi></td>
            <td className="number">{i.taken}</td><td className="number">{i.sold}</td><td className="number">{money(i.price, currency, true)}</td>
            <td>{i.hidden === 'admin' ? <GiveBack id={i.id} onDone={done} /> : <Button kind="other" aria-expanded={open === i.id} onClick={() => setOpen(open === i.id ? '' : i.id)}>{t('admin.takeDown')}</Button>}</td>
          </tr>,
          open === i.id && <tr key={`${i.id}-open`}><td colSpan={7}><Reason about={t('admin.takeDownAbout')} button={t('admin.takeDown')} onClose={() => setOpen('')} send={async (why) => done(await call<All>('POST', `/api/market/admin/items/${i.id}`, { hide: true, why }))} /></td></tr>,
        ]))}
      </Panel>
      <Panel title={t('admin.log')}>
        {table(t('admin.log'), [head('admin.when'), head('admin.who'), head('admin.what')], data.log.map((e, i) => (
          <tr key={i}><td>{formatDateTime(e.at, language)}</td><td><bdi>{e.who}</bdi></td><td>{t(`did.${e.did}`)} <bdi>{names.get(e.item ?? '')}</bdi>{e.words && e.words !== names.get(e.item ?? '') && <p className="hint"><bdi>{e.words}</bdi></p>}</td></tr>
        )))}
      </Panel>
    </Page>
  )
}

function Reason({ about, button, send, onClose }: { about: string; button: string; send: (why: string) => Promise<void>; onClose: () => void }) {
  const { t } = useText()
  const [why, setWhy] = useState('')
  const { busy, error, work } = useWork()
  const mistake = useMistakes(error)
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); void work(() => send(why)) }}>
      {error !== undefined && <ProblemNotice error={error} />}
      <p className="wide">{about}</p>
      <div className="wide"><Field autoFocus label={t('admin.why')} value={why} error={mistake('why')} onChange={(e) => setWhy(e.target.value)} /></div>
      <div className="actions"><Button type="submit" busy={busy}>{button}</Button><Button kind="other" onClick={onClose}>{t('cancel')}</Button></div>
    </form>
  )
}

function PayOut({ to, currency, onDone, onClose }: { to: Contributor; currency: string; onDone: (all: All) => void; onClose: () => void }) {
  const { t } = useText()
  const [amount, setAmount] = useState((to.owed / 100).toFixed(2))
  const [note, setNote] = useState('')
  const { busy, error, work } = useWork()
  const mistake = useMistakes(error)
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); void work(async () => onDone(await call<All>('POST', '/api/market/admin/payouts', { contributor: to.id, amount: readAmount(amount) || 0, owed: to.owed, note }))) }}>
      {error !== undefined && <ProblemNotice error={error} />}
      <p className="wide">{t('admin.payOutAbout')}</p>
      <Field autoFocus label={t('admin.amount', { currency })} inputMode="decimal" value={amount} error={mistake('payoutAmount')} onChange={(e) => setAmount(e.target.value)} />
      <Field label={t('admin.note')} value={note} error={mistake('payoutNote')} onChange={(e) => setNote(e.target.value)} />
      <div className="actions"><Button type="submit" busy={busy}>{t('admin.payOut')}</Button><Button kind="other" onClick={onClose}>{t('cancel')}</Button></div>
    </form>
  )
}

function GiveBack({ id, onDone }: { id: string; onDone: (all: All) => void }) {
  const { t } = useText()
  const { busy, error, work } = useWork()
  return <>{error !== undefined && <ProblemNotice error={error} />}<Button kind="other" busy={busy} onClick={() => work(async () => onDone(await call<All>('POST', `/api/market/admin/items/${id}`, { hide: false, why: '' })))}>{t('admin.giveBack')}</Button></>
}
