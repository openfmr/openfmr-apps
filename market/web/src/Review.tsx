import { Button, call, go, LongField, Page, Panel, ProblemNotice, saveSetupFile, Status, useMistakes, useText } from '@openfmr/kit'
import { useState } from 'react'
import { Contents } from './Contents'
import { useLoaded, useMoney, useWork } from './shared'

type Version = { number: number; label: string; from: string; to: string; name: string; summary: string; about: string; notes: string; price: number; state: string; setup: unknown; test?: { results: { version: string; wrong: string[] }[] } }
type Answer = { version: Version & { kind: string; by: string; contact: string; now?: Version }; currency: string }

export default function Review({ id, number }: { id: string; number: string }) {
  const { t } = useText()
  const money = useMoney()
  const address = `/api/market/admin/versions/${id}/${number}`
  const { data, instead } = useLoaded<Answer>(address)
  const [why, setWhy] = useState('')
  const { busy, error, work } = useWork()
  const mistake = useMistakes(error)
  const back = { href: '/admin', label: t('admin.title') }
  if (!data) return <Page title={t('admin.review')} tab={t('admin.review')} back={back}>{instead}</Page>
  const { version: v, currency } = data
  const decide = (approve: boolean) => work(async () => { await call('POST', address, { approve, why }); go('/admin', { ask: false }) })
  return (
    <Page title={<bdi>{v.name}</bdi>} tab={t('admin.review')} back={back}>
      {error !== undefined && <ProblemNotice error={error} />}
      <p><bdi>{v.summary}</bdi></p>
      <dl className="facts">
        <div><dt>{t('item.kind')}</dt><dd>{t(`kind.${v.kind}`)}</dd></div>
        <div><dt>{t('item.version')}</dt><dd>{t('item.build', { label: v.label, build: v.number })}</dd></div>
        <div><dt>{t('admin.tested')}</dt><dd>{v.test?.results.map((r) => <p key={r.version}>OpenFMR {r.version}: <Status kind={r.wrong.length ? 'bad' : 'ok'}>{r.wrong.length ? t('contribute.fitsNot', { wrong: r.wrong.join(', ') }) : t('contribute.fits')}</Status></p>)}</dd></div>
        <div><dt>{t('item.price')}</dt><dd>{money(v.price, currency, true)}</dd></div>
        <div><dt>{t('item.by')}</dt><dd><bdi>{v.by}</bdi></dd></div>
        <div><dt>{t('admin.contact')}</dt><dd><bdi>{v.contact}</bdi></dd></div>
      </dl>
      {v.now && <p>{t('admin.before', { number: v.now.label, price: money(v.now.price, currency, true) })}</p>}
      {v.about && <Panel title={t('item.about')}><p className="lines" dir="auto">{v.about}</p></Panel>}
      {v.notes && <Panel title={t('item.notes')}><p className="lines" dir="auto">{v.notes}</p></Panel>}
      <Panel title={t('item.contents')} actions={<Button kind="other" onClick={() => saveSetupFile(v.kind, v.setup)}>{t('admin.save')}</Button>}>
        <p className="hint">{t('admin.try')}</p>
        <Contents kind={v.kind} setup={v.setup} />
        <details><summary>{t('admin.raw')}</summary><pre className="wide-table" tabIndex={0}>{JSON.stringify(v.setup, null, 2)}</pre></details>
      </Panel>
      {v.state !== 'waiting' ? <p>{t('admin.decided')}</p> : (
        <Panel title={t('admin.review')}>
          <LongField label={t('admin.why')} hint={t('admin.whyHint')} rows={3} value={why} error={mistake('why')} onChange={(e) => setWhy(e.target.value)} />
          <div className="actions"><Button busy={busy} onClick={() => decide(true)}>{t('admin.approve')}</Button><Button kind="other" busy={busy} onClick={() => decide(false)}>{t('admin.refuse')}</Button></div>
        </Panel>
      )}
    </Page>
  )
}
