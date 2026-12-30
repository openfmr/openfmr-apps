// Fails when the screens become too heavy for a slow connection. What everybody loads first has
// one limit; parts that load when somebody opens them, such as the setup, have one each.
import { readdirSync, readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const firstKB = 100
const laterKB = 30
let failed = false
for (const app of ['clinic', 'market']) {
  console.log(app)
  const dist = new URL(`../${app}/web/dist/`, import.meta.url)
  const page = readFileSync(new URL('index.html', dist), 'utf8')
  let total = 0
  for (const file of readdirSync(new URL('assets/', dist))) {
    const size = gzipSync(readFileSync(new URL(`assets/${file}`, dist))).length / 1024
    const first = page.includes(`/assets/${file}`)
    if (first) total += size
    else if (size > laterKB) failed = true
    console.log(`${size.toFixed(1).padStart(7)} KB  ${file}${first ? '' : `  (later, of ${laterKB} KB allowed)`}`)
  }
  console.log(`${total.toFixed(1).padStart(7)} KB  compressed at first, of ${firstKB} KB allowed`)
  if (total === 0 || total > firstKB) failed = true
}
if (failed) process.exit(1)
