import { useSyncExternalStore, type AnchorHTMLAttributes, type MouseEvent } from 'react'

// Addresses hold ids at most, never names or other patient data: browsers remember them.

const changed = 'openfmr:address'

function subscribe(f: () => void) {
  addEventListener('popstate', f)
  addEventListener(changed, f)
  return () => {
    removeEventListener('popstate', f)
    removeEventListener(changed, f)
  }
}

export const usePath = () => useSyncExternalStore(subscribe, () => location.pathname)

export function go(path: string) {
  history.pushState(null, '', path)
  dispatchEvent(new Event(changed))
  scrollTo(0, 0)
}

export function Link({ href, onClick, ...rest }: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
  function click(e: MouseEvent<HTMLAnchorElement>) {
    onClick?.(e)
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    go(href)
  }
  return <a href={href} onClick={click} {...rest} />
}
