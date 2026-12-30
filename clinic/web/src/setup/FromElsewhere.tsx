import { Button, call, Field, Panel, ProblemNotice, readSetupFile, regional, saveSetupFile, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import './marketText'
import type { Kind } from './setups'

type Item = { id: string; name: string; summary: string; by: string; price: number }
type Market = { address: string; currency: string; items: Item[] }

/** Setups from the marketplace or from a file. Like a ready-made one, they only change the draft on the screen. */
export function FromElsewhere<S>({ kind, shown, onChange }: { kind: Kind<S>; shown: S; onChange: (setup: S) => void }) {
  const { t, language } = useText()
  const [market, setMarket] = useState<Market>()
  const [away, setAway] = useState(false)
  const [asking, setAsking] = useState<Item>()
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [done, setDone] = useState('')
  const chooser = useRef<HTMLInputElement>(null)
  const status = useRef<HTMLParagraphElement>(null)
  const address = `/api/market/${kind.name}`
  const own = kind.shared!.own
  useEffect(() => {
    const stop = new AbortController()
    call<Market>('GET', address, undefined, stop.signal).then(setMarket, () => stop.signal.aborted || setAway(true))
    return () => stop.abort()
  }, [address])

  async function get(name: string, work: () => Promise<{ setup: S }>) {
    setBusy(true)
    setError(undefined)
    setDone('')
    try {
      const { setup } = await work()
      // The clinic's name, logo and notice stay.
      onChange({ ...setup, ...Object.fromEntries(own.filter((key) => shown[key] !== undefined).map((key) => [key, shown[key]])) })
      setDone(t('market.done', { name }))
      setAsking(undefined)
      setCode('')
      status.current?.focus()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  const take = (item: Item) => get(item.name, () => call('POST', `${address}/take`, { id: item.id, code: item.price ? code : '' }))
  async function open(file?: File) {
    if (chooser.current) chooser.current.value = '' // so that the same file can be chosen again
    if (!file) return
    const read = await readSetupFile(file)
    if (read?.kind === kind.name) return get(file.name, () => call('POST', `${address}/check`, { setup: read.setup }))
    setDone(t(read ? 'market.otherFile' : 'market.noFile'))
  }
  const save = () => saveSetupFile(kind.name, Object.fromEntries(Object.entries(shown as object).filter(([key]) => !(own as string[]).includes(key))))
  const price = (item: Item) => (item.price ? new Intl.NumberFormat(regional(language), { style: 'currency', currency: market!.currency, currencyDisplay: 'code' }).format(item.price / 100) : t('market.free'))
  return (
    <Panel title={t('market.title')}>
      <p className="hint">{t('market.hint')}</p>
      {error !== undefined && <ProblemNotice error={error} />}
      <p role="status" ref={status} tabIndex={-1}>{done}</p>
      {away && <p>{t('problem.market_unreachable')}</p>}
      {market?.address && market.items.length === 0 && <p>{t('market.none')}</p>}
      {market && market.items.length > 0 && (
        <table role="table" className="table field-table">
          <thead role="rowgroup"><tr role="row"><th role="columnheader" scope="col">{t('market.name')}</th><th role="columnheader" scope="col">{t('market.by')}</th><th role="columnheader" scope="col">{t('market.price')}</th><th role="columnheader" scope="col"><span className="hidden">{t('market.use')}</span></th></tr></thead>
          <tbody role="rowgroup">
            {market.items.map((item) => (
              <tr key={item.id} role="row">
                <th role="rowheader" scope="row"><bdi>{item.name}</bdi><p className="hint"><bdi>{item.summary}</bdi></p></th>
                <td role="cell"><bdi>{item.by}</bdi></td>
                <td role="cell">{price(item)}</td>
                <td role="cell">
                  {asking?.id === item.id ? (
                    <form className="form" onSubmit={(e) => { e.preventDefault(); void take(item) }}>
                      <Field autoFocus label={t('market.code')} hint={t('market.codeHint')} autoComplete="off" value={code} onChange={(e) => setCode(e.target.value)} />
                      <a href={`${market.address}/items/${encodeURIComponent(item.id)}`} target="_blank" rel="noreferrer">{t('market.buy')}</a>
                      <div className="actions"><Button type="submit" busy={busy}>{t('market.use')}</Button><Button kind="other" onClick={() => setAsking(undefined)}>{t('setup.goBack')}</Button></div>
                    </form>
                  ) : <Button kind="other" busy={busy} aria-label={t('market.useThis', { name: item.name })} onClick={() => (item.price ? (setAsking(item), setCode('')) : void take(item))}>{t('market.use')}</Button>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <div className="actions">
        <Button kind="other" busy={busy} onClick={() => chooser.current?.click()}>{t('market.open')}</Button>
        <Button kind="other" onClick={save}>{t('market.save')}</Button>
        <input ref={chooser} type="file" accept=".json,application/json" hidden aria-label={t('market.open')} onChange={(e) => void open(e.target.files?.[0])} />
      </div>
      {own.length > 0 && <p className="hint">{t(`market.own.${kind.name}`)}</p>}
    </Panel>
  )
}
