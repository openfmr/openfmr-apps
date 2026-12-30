import { Button, call, formatDateTime, Link, Page, ProblemNotice, Status, useText } from '@openfmr/kit'
import { useLoaded, useMoney, useWork } from './shared'

export type Sale = { id: string; item: string; name: string; kind: string; price: number; state: 'started' | 'paid' | 'review' | 'refunded'; detail?: string; code?: string; used: number; started: string; settled?: string; by?: string; share?: number; incentive?: number; reference?: string }
type Answer = { purchases: Sale[]; currency: string }

export const looks = { started: 'warn', paid: 'ok', review: 'warn', refunded: 'plain' } as const

export function Purchases() {
  const { t, language } = useText()
  const money = useMoney()
  const { data, setData, instead } = useLoaded<Answer>('/api/market/purchases')
  const { busy, error, work } = useWork()
  return (
    <Page title={t('mine.title')} tab={t('mine.title')}>
      {error !== undefined && <ProblemNotice error={error} />}
      {instead}
      {data && data.purchases.length === 0 && <p>{t('mine.none')}</p>}
      {data && data.purchases.length > 0 && (
        <>
          <p>{t('mine.codeAbout')}</p>
          <div className="wide-table" tabIndex={0} role="region" aria-label={t('mine.title')}>
            <table className="table">
              <thead><tr><th scope="col">{t('item.name')}</th><th scope="col">{t('mine.date')}</th><th scope="col">{t('mine.state')}</th><th scope="col">{t('mine.code')}</th><th scope="col" className="number">{t('item.price')}</th></tr></thead>
              <tbody>
                {data.purchases.map((p) => (
                  <tr key={p.id}>
                    <td><Link href={`/items/${p.item}`}><bdi>{p.name}</bdi></Link><p className="hint">{t(`kind.${p.kind}`)}</p></td>
                    <td>{formatDateTime(p.settled || p.started, language)}</td>
                    <td><Status kind={looks[p.state]}>{t(`sale.${p.state}`)}</Status></td>
                    <td>{p.code ? <><span className="code">{p.code}</span><p className="hint">{t('mine.used', { count: p.used })}</p></>
                      : p.state === 'started' && <Button kind="other" busy={busy} onClick={() => work(async () => setData(await call<Answer>('POST', `/api/market/purchases/${p.id}/check`)))}>{t('mine.check')}</Button>}</td>
                    <td className="number">{money(p.price, data.currency)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </Page>
  )
}
