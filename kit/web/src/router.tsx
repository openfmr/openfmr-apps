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

/** Compares an address with a pattern such as `/patients/:id`, and returns its parts, or null. */
export function match(pattern: string, path: string): Record<string, string> | null {
  const wanted = pattern.split('/')
  const got = path.split('/')
  if (wanted.length !== got.length) return null
  const parts: Record<string, string> = {}
  for (const [i, w] of wanted.entries()) {
    if (!w.startsWith(':')) {
      if (w !== got[i]) return null
    } else if (/^[A-Za-z0-9.-]{1,64}$/.test(got[i]!)) parts[w.slice(1)] = got[i]!
    else return null
  }
  return parts
}
