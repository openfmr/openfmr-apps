// Calls to the app's own server. The browser never talks to the engine.

export type FieldProblem = { name: string; code: string }

/** Something went wrong. Screens choose the words by `code`. */
export class Problem extends Error {
  constructor(
    readonly code: string,
    readonly fields: FieldProblem[] = [],
  ) {
    super(code)
  }
}

let onLoginNeeded = () => {}

/** Says what to do when the login has ended, whatever screen is open. */
export function whenLoginNeeded(f: () => void) {
  onLoginNeeded = f
}

export async function call<T>(method: string, address: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  let response: Response
  try {
    response = await fetch(address, {
      method,
      signal,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch (e) {
    if (signal?.aborted) throw e
    throw new Problem('offline')
  }
  if (response.status === 204) return undefined as T
  const answer = await response.json().catch(() => null)
  if (response.ok && answer !== null) return answer as T
  if (response.status === 401) onLoginNeeded()
  throw new Problem(answer?.code ?? 'internal', answer?.fields ?? [])
}
