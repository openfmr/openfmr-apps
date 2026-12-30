import { Button, call, formatDateTime, Link, Page, Panel, ProblemNotice, useText } from '@openfmr/kit'
import { useContext } from 'react'
import { Contents } from './Contents'
import { useLoaded, useMoney, useWork, Who } from './shared'

type Whole = { id: string; kind: string; name: string; summary: string; price: number; by: string; byAbout: string; version: number; approved: string; taken: number; about: string; notes: string; setup?: unknown; currency: string; selling: boolean; purchase?: string }

export function Item({ id }: { id: string }) {
  const { t, language } = useText()
  const money = useMoney()
  const { loggedIn } = useContext(Who)
  const { data: item, instead } = useLoaded<Whole>(`/api/market/items/${id}`)
  const { busy, error, work } = useWork()
  if (!item) return <Page title={t('list.title')} tab={t('list.title')} back={{ href: '/', label: t('back') }}>{instead}</Page>
  const buy = (method: string) => work(async () => {
    const { address } = await call<{ address: string }>('POST', `/api/market/items/${id}/buy`, { method, price: item.price })
    location.assign(address)
  })
  const kind = t(`kind.${item.kind}`)
  return (
    <Page title={<bdi>{item.name}</bdi>} tab={item.name} back={{ href: '/', label: t('back') }}>
      {error !== undefined && <ProblemNotice error={error} />}
      <p><bdi>{item.summary}</bdi></p>
      <dl className="facts">
        <div><dt>{t('item.kind')}</dt><dd>{kind}</dd></div>
        <div><dt>{t('item.price')}</dt><dd>{money(item.price, item.currency, true)}</dd></div>
        <div><dt>{t('item.by')}</dt><dd><bdi>{item.by}</bdi></dd></div>
        <div><dt>{t('item.version')}</dt><dd>{item.version}</dd></div>
        <div><dt>{t('item.approved')}</dt><dd>{formatDateTime(item.approved, language)}</dd></div>
        <div><dt>{t('item.taken')}</dt><dd>{item.taken}</dd></div>
      </dl>
      {item.price > 0 && (
        <Panel title={t('item.buy')}>
          {item.purchase ? <p>{t('item.yours')} <Link href="/purchases">{t('mine.title')}</Link></p> : !item.selling ? <p>{t('item.notSelling')}</p> : (
            <>
              <p>{t('item.buyAbout')}</p>
              <div className="actions">
                {loggedIn ? <><Button busy={busy} onClick={() => buy('card')}>{t('item.card')}</Button><Button kind="other" busy={busy} onClick={() => buy('connectips')}>{t('item.connectips')}</Button></>
                  : <Link className="button main" href="/login">{t('item.loginToBuy')}</Link>}
              </div>
            </>
          )}
        </Panel>
      )}
      <Panel title={t('item.use')}>
        <ol>
          <li>{t('item.step1', { kind })}</li>
          <li>{t(item.price ? 'item.step2code' : 'item.step2', { name: item.name })}</li>
          <li>{t('item.step3')}</li>
        </ol>
      </Panel>
      {item.about && <Panel title={t('item.about')}><p className="lines" dir="auto">{item.about}</p></Panel>}
      {item.notes && <Panel title={t('item.notes')}><p className="lines" dir="auto">{item.notes}</p></Panel>}
      <Panel title={t('item.contents')}>{item.setup ? <Contents kind={item.kind} setup={item.setup} /> : <p>{t('item.hiddenContents')}</p>}</Panel>
      {item.byAbout && <Panel title={t('item.contributor')}><p className="lines" dir="auto">{item.byAbout}</p></Panel>}
    </Page>
  )
}
