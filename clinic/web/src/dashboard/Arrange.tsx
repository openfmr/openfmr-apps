import { Button, useText } from '@openfmr/kit'
import { useEffect, useRef, useState } from 'react'
import { fixed, type Placed } from './blocks'

/** Shows, hides and orders blocks. Only an administrator can also require them, so that nobody hides them. */
export default function Arrange({ blocks, requiring, onChange }: { blocks: Placed[]; requiring?: boolean; onChange: (blocks: Placed[]) => void }) {
  const { t } = useText()
  const [moved, setMoved] = useState('')
  const table = useRef<HTMLTableElement>(null)
  const focusNext = useRef('')
  useEffect(() => {
    if (focusNext.current) table.current?.querySelector<HTMLElement>(`[data-part="${focusNext.current}"]`)?.focus()
    focusNext.current = ''
  }, [blocks])

  // A block that the clinic doesn't show has no place in its setup.
  const last = (requiring ? blocks.filter((b) => !b.hidden).length : blocks.length) - 1
  const set = (id: string, change: Partial<Placed>, part: string) => {
    focusNext.current = `${id}-${part}` // the row may move
    onChange(blocks.map((b) => (b.id === id ? { ...b, ...change } : b)))
  }
  function move(from: number, to: number) {
    const next = [...blocks]
    next.splice(to, 0, ...next.splice(from, 1))
    setMoved(t('setup.moved', { field: t(`dashboard.block.${blocks[from]!.id}`), place: to + 1 }))
    // At an end only the other button still works.
    const way = to === 0 ? 'down' : to === last ? 'up' : to < from ? 'up' : 'down'
    focusNext.current = `${blocks[from]!.id}-${way}`
    onChange(next)
  }
  return (
    <>
      <table className="table" ref={table} aria-label={t('dashboard.blocks')}>
        <thead><tr><th scope="col">{t('dashboard.block')}</th><th scope="col">{t('setup.shown')}</th>{requiring && <th scope="col">{t('dashboard.always')}</th>}<th scope="col">{t('setup.order')}</th></tr></thead>
        <tbody>
          {blocks.map((b, i) => {
            const field = t(`dashboard.block.${b.id}`)
            const find = b.id === 'find'
            return (
              <tr key={b.id}>
                <th scope="row">{field}</th>
                <td><input type="checkbox" data-part={`${b.id}-show`} aria-label={t('setup.showField', { field })} checked={!b.hidden} disabled={requiring ? find : fixed(b)} onChange={(e) => set(b.id, { hidden: !e.target.checked, required: e.target.checked && b.required }, 'show')} /></td>
                {requiring && <td><input type="checkbox" data-part={`${b.id}-always`} aria-label={t('dashboard.alwaysBlock', { field })} checked={fixed(b)} disabled={find || b.hidden} onChange={(e) => set(b.id, { required: e.target.checked }, 'always')} /></td>}
                <td>
                  <div className="actions">
                    <Button kind="other" data-part={`${b.id}-up`} disabled={i === 0 || i > last} aria-label={t('setup.upField', { field })} onClick={() => move(i, i - 1)}>{t('setup.up')}</Button>
                    <Button kind="other" data-part={`${b.id}-down`} disabled={i >= last} aria-label={t('setup.downField', { field })} onClick={() => move(i, i + 1)}>{t('setup.down')}</Button>
                  </div>
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
      <p className="hidden" role="status">{moved}</p>
    </>
  )
}
