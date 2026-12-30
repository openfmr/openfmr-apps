import { Button, call, Panel, ProblemNotice, readSetupFile, regional, saveSetupFile, Status, useText } from '@openfmr/kit'
import { useCallback, useEffect, useRef, useState } from 'react'
import './marketText'
import type { Kind } from './setups'

type Item = {
  id: string; name: string; summary: string; by: string; price: number; number: number; label: string; notes: string; from: string; to: string
  fits: boolean; bought: boolean; ready: boolean; waits: boolean; review: boolean; had: number; hadLabel: string; now: boolean; hidden: boolean
}
type Market = { address: string; openfmr: string; currency: string; selling: boolean; items: Item[] }

type Props<S> = { kind: Kind<S>; shown: S; /** Whether something on the screen is not saved. */ edited: boolean; /** Whether a saved draft waits. */ draft: boolean; onChange: (setup: S) => void; onInstalled: () => Promise<void> }

/** Apps from the marketplace, which install and switch on by themselves, and files, which only fill the draft. */
export function FromElsewhere<S>({ kind, shown, edited, draft, onChange, onInstalled }: Props<S>) {
  const { t, language } = useText()
  const [market, setMarket] = useState<Market>()
  const [away, setAway] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [done, setDone] = useState('')
  const chooser = useRef<HTMLInputElement>(null)
  const status = useRef<HTMLParagraphElement>(null)
  const latest = useRef(onInstalled)
  latest.current = onInstalled
  const address = `/api/market/${kind.name}`
  const own = kind.shared!.own
  // Whoever comes from the marketplace's own page chose something there. A link never installs it.
  const [chosen] = useState(() => new URLSearchParams(location.search).get('install'))

  const get = useCallback(async (item: Item, number: number) => {
    const { label } = await call<{ label: string }>('POST', `${address}/install`, { id: item.id, number })
    await latest.current()
    setDone(t(draft ? 'market.installedDraft' : 'market.installed', { name: item.name, label }))
  }, [address, draft, t])
  const load = useCallback(async (stop?: AbortSignal) => {
    const next = await call<Market>('GET', address, undefined, stop)
    setMarket(next)
    return next
  }, [address])
  const start = useRef({ get, load })
  start.current = { get, load }
  useEffect(() => {
    const stop = new AbortController()
    async function begin() {
      let found: Market
      try {
        found = await start.current.load(stop.signal)
      } catch {
        return stop.signal.aborted || setAway(true)
      }
      // Somebody of this clinic bought these, and this is the moment they come back from paying.
      const ready = found.items.filter((i) => i.ready)
      if (!ready.length || stop.signal.aborted) return
      setBusy(true)
      try {
        for (const item of ready) await start.current.get(item, 0)
        await start.current.load()
        status.current?.focus()
      } catch (e) {
        setError(e)
      } finally {
        setBusy(false)
      }
    }
    void begin()
    return () => stop.abort()
  }, [address])

  async function work(f: () => Promise<unknown>) {
    setBusy(true)
    setError(undefined)
    setDone('')
    try {
      await f()
      status.current?.focus()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  const install = (item: Item, number: number) => work(async () => {
    await get(item, number)
    await load()
  })
  const buy = (item: Item) => work(async () => location.assign((await call<{ address: string }>('POST', `${address}/buy`, { id: item.id, price: item.price })).address))

  async function open(file?: File) {
    if (chooser.current) chooser.current.value = '' // so that the same file can be chosen again
    if (!file) return
    const read = await readSetupFile(file)
    if (read?.kind !== kind.name) return setDone(t(read ? 'market.otherFile' : 'market.noFile'))
    await work(async () => {
      const { setup } = await call<{ setup: S }>('POST', `${address}/check`, { setup: read.setup })
      // The clinic's name, logo and notice stay.
      onChange({ ...setup, ...Object.fromEntries(own.filter((key) => shown[key] !== undefined).map((key) => [key, shown[key]])) })
      setDone(t('market.opened', { name: file.name }))
    })
  }
  const save = () => saveSetupFile(kind.name, Object.fromEntries(Object.entries(shown as object).filter(([key]) => !(own as string[]).includes(key))))
  const price = (item: Item) => new Intl.NumberFormat(regional(language), { style: 'currency', currency: market!.currency, currencyDisplay: 'code' }).format(item.price / 100)
  const items = [...(market?.items ?? [])].sort((a, b) => Number(b.id === chosen) - Number(a.id === chosen))
  const blocked = busy || edited

  const actions = (item: Item) => {
    const newer = item.had > 0 && item.number > item.had
    const button = (key: string, onClick: () => void, main = false) => <Button kind={main ? 'main' : 'other'} disabled={blocked} aria-label={t(`${key}This`, { name: item.name })} onClick={onClick}>{t(key)}</Button>
    if (item.review) return <p>{t('market.review')}</p>
    const sold = item.fits && !item.bought && market!.selling
    if (newer && sold) return button('market.buy', () => buy(item))
    if (item.had && !item.now) return <>{button('market.back', () => install(item, item.had))}{newer && item.bought && item.fits && button('market.update', () => install(item, item.number))}</>
    if (item.had) return newer && item.bought && item.fits ? button('market.update', () => install(item, item.number)) : null
    if (!item.fits) return null
    if (item.bought) return button('market.install', () => install(item, 0), item.id === chosen)
    if (item.waits) return <Button kind="other" busy={busy} onClick={() => work(async () => { const next = await load(); for (const i of next.items) if (i.ready) await install(i, 0) })}>{t('market.look')}</Button>
    return market!.selling ? button('market.buy', () => buy(item), item.id === chosen) : <p>{t('market.notSelling')}</p>
  }
  return (
    <Panel title={t('market.title')}>
      {error !== undefined && <ProblemNotice error={error} />}
      <p role="status" ref={status} tabIndex={-1}>{done}</p>
      {away && <p>{t('problem.market_unreachable')}</p>}
      {market?.address && market.items.length === 0 && <p>{t('market.none')}</p>}
      {items.length > 0 && (
        <>
          <p className="hint">{t(edited ? 'market.saveFirst' : 'market.hint')} {t('market.version', { version: market!.openfmr })}</p>
          <table role="table" className="table field-table">
            <thead role="rowgroup"><tr role="row"><th role="columnheader" scope="col">{t('market.name')}</th><th role="columnheader" scope="col">{t('market.by')}</th><th role="columnheader" scope="col">{t('market.price')}</th><th role="columnheader" scope="col"><span className="hidden">{t('market.install')}</span></th></tr></thead>
            <tbody role="rowgroup">
              {items.map((item) => (
                <tr key={item.id} role="row">
                  <th role="rowheader" scope="row">
                    <bdi>{item.name}</bdi> {item.id === chosen && <Status>{t('market.chosen')}</Status>}{item.now && <Status kind="ok">{t('market.now', { label: item.hadLabel })}</Status>}
                    <p className="hint"><bdi>{item.summary}</bdi></p>
                    {item.had > 0 && item.number > item.had && <p className="hint">{t('market.newer', { label: item.label })} <bdi>{item.notes}</bdi></p>}
                    {!item.fits && <p className="hint">{t('market.fitsNot', { from: item.from, to: item.to })}</p>}
                    {item.waits && !item.bought && <p className="hint">{t('market.waits')}</p>}
                  </th>
                  <td role="cell"><bdi>{item.by}</bdi></td>
                  <td role="cell">{item.price === 0 ? t('market.free') : item.bought ? t('market.bought') : price(item)}</td>
                  <td role="cell"><div className="actions">{actions(item)}</div></td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
      <p className="hint">{t('market.fileHint')} {own.length > 0 && t(`market.own.${kind.name}`)}</p>
      <div className="actions">
        <Button kind="other" busy={busy} onClick={() => chooser.current?.click()}>{t('market.open')}</Button>
        <Button kind="other" onClick={save}>{t('market.save')}</Button>
        <input ref={chooser} type="file" accept=".json,application/json" hidden aria-label={t('market.open')} onChange={(e) => void open(e.target.files?.[0])} />
      </div>
    </Panel>
  )
}
