import { Button, call, Field, Page, Panel, ProblemNotice, useMistakes, useText } from '@openfmr/kit'
import { useEffect, useState } from 'react'
import { useLoaded, useMoney, useWork } from './shared'

type Order = { name: string; kind: string; by: string; label: string; price: number; currency: string; methods: string[]; state: 'open' | 'started' | 'review' | 'paid'; host: string; back: string }
type Start = { address: string; fields?: Record<string, string> }

const logos: Record<string, string> = { esewa: '/pay/esewa.png', connectips: '/pay/connectips.png' }

/** Where a clinic pays. No account is needed. Afterwards its own app installs what it bought. */
export default function Checkout({ id }: { id: string }) {
  const { t } = useText()
  const money = useMoney()
  const { data: order, setData, instead } = useLoaded<Order>(`/api/market/orders/${id}`)
  const [email, setEmail] = useState('')
  const { busy, error, work } = useWork()
  const mistake = useMistakes(error)
  const state = order?.state
  // Some payments take a while to be known. Whoever waits here goes on by themselves.
  useEffect(() => {
    if (state !== 'started') return
    const timer = setInterval(() => void call<Order>('GET', `/api/market/orders/${id}`).then(setData, () => {}), 5000)
    return () => clearInterval(timer)
  }, [state, id, setData])
  useEffect(() => {
    if (state === 'paid') location.replace(order!.back)
  }, [state, order])

  const pay = (method: string) => work(async () => {
    const start = await call<Start>('POST', `/api/market/orders/${id}/pay`, { method, email })
    if (!start.fields) return location.assign(start.address)
    const form = Object.assign(document.createElement('form'), { method: 'post', action: start.address })
    for (const [name, value] of Object.entries(start.fields)) form.append(Object.assign(document.createElement('input'), { type: 'hidden', name, value }))
    document.body.append(form)
    form.submit()
  })
  const button = (method: string) => (
    <Button key={method} kind="other" busy={busy} onClick={() => pay(method)}>
      {logos[method] && <img className="logo" src={logos[method]} alt="" />}{t(`pay.${method}`)}
    </Button>
  )
  if (!order) return <Page title={t('pay.title')} tab={t('pay.title')}>{instead}</Page>
  const near = order.methods.filter((m) => m !== 'card')
  return (
    <Page title={t('pay.title')} tab={t('pay.title')}>
      {error !== undefined && <ProblemNotice error={error} />}
      <dl className="facts">
        <div><dt>{t('item.name')}</dt><dd><bdi>{order.name}</bdi> {order.label}</dd></div>
        <div><dt>{t('item.kind')}</dt><dd>{t(`kind.${order.kind}`)}</dd></div>
        <div><dt>{t('item.by')}</dt><dd><bdi>{order.by}</bdi></dd></div>
        <div><dt>{t('item.price')}</dt><dd>{money(order.price, order.currency)}</dd></div>
        <div><dt>{t('pay.for')}</dt><dd><bdi>{order.host}</bdi></dd></div>
      </dl>
      {order.state === 'paid' && <p role="status">{t('pay.paid')} <a href={order.back}>{t('pay.back')}</a></p>}
      {order.state === 'review' && <p role="status">{t('pay.review')}</p>}
      {order.state === 'started' && <p role="status">{t('pay.started')}</p>}
      {(order.state === 'open' || order.state === 'started') && (
        <Panel title={t(order.state === 'started' ? 'pay.again' : 'pay.how')}>
          <p>{t('pay.about', { host: order.host })}</p>
          <Field label={t('pay.email')} hint={t('pay.emailHint')} type="email" autoComplete="email" value={email} error={mistake('contact')} onChange={(e) => setEmail(e.target.value)} />
          {near.length > 0 && <><h3>{t('pay.nepal')}</h3><div className="actions">{near.map(button)}</div></>}
          {order.methods.includes('card') && <><h3>{t('pay.anywhere')}</h3><div className="actions">{button('card')}</div></>}
        </Panel>
      )}
      <p><a href={order.back}>{t('pay.back')}</a></p>
    </Page>
  )
}
