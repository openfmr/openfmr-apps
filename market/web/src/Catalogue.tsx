import { Field, Link, Page, useText } from '@openfmr/kit'
import { useId, useState } from 'react'
import { kinds, useLoaded, useMoney } from './shared'

type Listed = { id: string; kind: string; name: string; summary: string; price: number; by: string; taken: number }

/** Everything that is offered. The address has no search words, and the server gets none. */
export function Catalogue() {
  const { t, language } = useText()
  const money = useMoney()
  const { data, instead } = useLoaded<{ items: Listed[]; currency: string }>('/api/market/items')
  const [words, setWords] = useState('')
  const [kind, setKind] = useState('')
  const [free, setFree] = useState('')
  const id = useId()
  const wanted = words.toLocaleLowerCase(language).split(/\s+/).filter(Boolean)
  const found = (data?.items ?? []).filter((i) => (!kind || i.kind === kind) && (!free || i.price === 0)
    && wanted.every((w) => `${i.name} ${i.summary} ${i.by} ${t(`kind.${i.kind}`)}`.toLocaleLowerCase(language).includes(w)))
  return (
    <Page title={t('list.title')} tab={t('list.title')}>
      <p>{t('list.about')}</p>
      {instead}
      {data && data.items.length === 0 && <p>{t('list.empty')}</p>}
      {data && data.items.length > 0 && (
        <>
          <div className="filters">
            <Field label={t('list.find')} type="search" value={words} onChange={(e) => setWords(e.target.value)} />
            <div className="field">
              <label htmlFor={`${id}-kind`}>{t('list.kind')}</label>
              <select id={`${id}-kind`} value={kind} onChange={(e) => setKind(e.target.value)}>
                <option value="">{t('list.all')}</option>
                {kinds.map((k) => <option key={k} value={k}>{t(`kind.${k}`)}</option>)}
              </select>
            </div>
            <div className="field">
              <label htmlFor={`${id}-price`}>{t('list.price')}</label>
              <select id={`${id}-price`} value={free} onChange={(e) => setFree(e.target.value)}>
                <option value="">{t('list.all')}</option>
                <option value="free">{t('list.free')}</option>
              </select>
            </div>
          </div>
          <p role="status">{found.length ? t('list.count', { count: found.length }) : t('list.none')}</p>
          {found.length > 0 && (
            <div className="wide-table" tabIndex={0} role="region" aria-label={t('list.title')}>
              <table className="table short">
                <thead><tr><th scope="col">{t('item.name')}</th><th scope="col" className="not-on-phone">{t('item.kind')}</th><th scope="col" className="not-on-phone">{t('item.by')}</th><th scope="col" className="number not-on-phone">{t('item.taken')}</th><th scope="col" className="number">{t('item.price')}</th></tr></thead>
                <tbody>
                  {found.map((i) => (
                    <tr key={i.id}>
                      <td><Link href={`/items/${i.id}`}><bdi>{i.name}</bdi></Link><p className="hint"><bdi>{i.summary}</bdi></p><p className="hint on-phone">{t(`kind.${i.kind}`)} · <bdi>{i.by}</bdi></p></td>
                      <td className="not-on-phone">{t(`kind.${i.kind}`)}<p className="hint">{t(`about.${i.kind}`)}</p></td>
                      <td className="not-on-phone"><bdi>{i.by}</bdi></td>
                      <td className="number not-on-phone">{i.taken}</td>
                      <td className="number">{money(i.price, data.currency, true)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </Page>
  )
}
