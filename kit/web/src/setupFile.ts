/** A part of a clinic's setup as a file, to give to another clinic or to the marketplace. */
export type SetupFile = { openfmr: 'setup'; kind: string; setup: unknown }

/** Gives the browser a file to save. */
export function saveSetupFile(kind: string, setup: unknown) {
  const address = URL.createObjectURL(new Blob([JSON.stringify({ openfmr: 'setup', kind, setup } satisfies SetupFile, null, 2)], { type: 'application/json' }))
  Object.assign(document.createElement('a'), { href: address, download: `openfmr-${kind}.json` }).click()
  setTimeout(() => URL.revokeObjectURL(address), 10_000)
}

/** Reads such a file, or returns undefined if it is something else. Only the server knows whether a clinic can use it. */
export async function readSetupFile(file: File): Promise<SetupFile | undefined> {
  try {
    const read = JSON.parse(file.size < 1_000_000 ? await file.text() : '') as SetupFile
    if (read.openfmr === 'setup' && typeof read.kind === 'string' && read.setup && typeof read.setup === 'object') return read
  } catch { /* not such a file */ }
}
