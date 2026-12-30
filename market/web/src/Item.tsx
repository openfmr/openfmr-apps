import { Button, Field, formatDateTime, Page, Panel, useText } from '@openfmr/kit'
import { useState, type FormEvent } from 'react'
import { Contents } from './Contents'
import { useLoaded, useMoney } from './shared'

type Whole = { id: string; kind: string; name: string; summary: string; price: number; by: string; byAbout: string; version: number; label: string; from: string; to: string; approved: string; taken: number; about: string; notes: string; setup?: unknown; currency: string; selling: boolean }

/** The page of a clinic's app that installs or buys something, or undefined if this is no such address. */
export function clinicPage(address: string, kind: string, id: string) {
  try {
    const text = address.trim()
    const url = new URL(/^https?:\/\//i.test(text) ? text : `https://${text}`)
    const here = ['localhost', '127.0.0.1'].includes(url.hostname)
    if (url.username || (url.protocol !== 'https:' && !here) || (!here && !url.hostname.includes('.'))) return undefined
    return `${url.origin}/setup/${kind}?install=${encodeURIComponent(id)}`
  } catch {
    return undefined
  }
}

export function Item({ id }: { id: string }) {
  const { t, language } = useText()
  const money = useMoney()
  const { data: item, instead } = useLoaded<Whole>(`/api/market/items/${id}`)
  const [address, setAddress] = useState('')
  const [wrong, setWrong] = useState(false)
  if (!item) return <Page title={t('list.title')} tab={t('list.title')} back={{ href: '/', label: t('back') }}>{instead}</Page>
  function goThere(e: FormEvent) {
    e.preventDefault()
    const page = clinicPage(address, item!.kind, item!.id)
    setWrong(!page)
    if (page) location.assign(page)
  }
  return (
    <Page title={<bdi>{item.name}</bdi>} tab={item.name} back={{ href: '/', label: t('back') }}>
      <p><bdi>{item.summary}</bdi></p>
      <dl className="facts">
        <div><dt>{t('item.kind')}</dt><dd>{t(`kind.${item.kind}`)}</dd></div>
        <div><dt>{t('item.price')}</dt><dd>{money(item.price, item.currency, true)}</dd></div>
        <div><dt>{t('item.by')}</dt><dd><bdi>{item.by}</bdi></dd></div>
        <div><dt>{t('item.version')}</dt><dd>{t('item.build', { label: item.label, build: item.version })}</dd></div>
        <div><dt>{t('item.works')}</dt><dd>{t('item.span', { from: item.from, to: item.to })}</dd></div>
        <div><dt>{t('item.approved')}</dt><dd>{formatDateTime(item.approved, language)}</dd></div>
        <div><dt>{t('item.taken')}</dt><dd>{item.taken}</dd></div>
      </dl>
      <Panel title={t(item.price ? 'item.buy' : 'item.install')}>
        {item.price > 0 && !item.selling ? <p>{t('item.notSelling')}</p> : (
          <form className="form" onSubmit={goThere}>
            <p className="wide">{t(item.price ? 'item.buyAbout' : 'item.installAbout')}</p>
            <Field label={t('item.clinic')} hint={t('item.clinicHint')} type="text" inputMode="url" autoComplete="url" value={address} error={wrong ? t('field.clinic') : undefined} onChange={(e) => setAddress(e.target.value)} />
            <div className="actions"><Button type="submit">{t('item.go')}</Button></div>
          </form>
        )}
        <p className="hint">{t('item.orThere', { place: t(`place.${item.kind}`) })}</p>
      </Panel>
      <Panel title={t('item.notes')}><p className="lines" dir="auto">{item.notes}</p></Panel>
      {item.about && <Panel title={t('item.about')}><p className="lines" dir="auto">{item.about}</p></Panel>}
      <Panel title={t('item.contents')}>{item.setup ? <Contents kind={item.kind} setup={item.setup} /> : <p>{t('item.hiddenContents')}</p>}</Panel>
      {item.byAbout && <Panel title={t('item.contributor')}><p className="lines" dir="auto">{item.byAbout}</p></Panel>}
    </Page>
  )
}
