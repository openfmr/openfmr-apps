// Fails when the screens become too heavy for a slow connection.
import { readdirSync, readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const limitKB = 100
const folder = new URL('../clinic/web/dist/assets/', import.meta.url)
let total = 0
for (const file of readdirSync(folder)) {
  const size = gzipSync(readFileSync(new URL(file, folder))).length / 1024
  total += size
  console.log(`${size.toFixed(1).padStart(7)} KB  ${file}`)
}
console.log(`${total.toFixed(1).padStart(7)} KB  compressed, of ${limitKB} KB allowed`)
if (total > limitKB) process.exit(1)
