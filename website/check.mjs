// Checks the website as it is served: node website/check.mjs ADDRESS [FOLDER-FOR-PICTURES]
// Sizes, accessibility (axe), links, search details, the rules for browsers, and no requests to other sites.
import { AxeBuilder } from '@axe-core/playwright'
import { chromium } from '@playwright/test'

const [address, pictures] = process.argv.slice(2)
const problems = []
const must = (good, what) => good || problems.push(what)
const browser = await chromium.launch({ channel: 'chrome' })
const paths = ['/', '/security', '/no-such-page']
await Promise.all([[360, 740], [768, 1000], [1360, 850]].map(async ([width, height]) => {
  const page = await (await browser.newContext({ viewport: { width, height } })).newPage()
  page.on('request', (r) => must(r.url().startsWith(address) || r.url().startsWith('data:'), `asks another site: ${r.url()}`))
  page.on('console', (m) => m.type() === 'error' && !m.text().includes('404') && problems.push(`${width}: ${m.text()}`))
  for (const path of paths) {
    const where = `${path} at ${width}`
    const answer = await page.goto(address + path, { waitUntil: 'load' })
    must(answer.status() === (path === '/no-such-page' ? 404 : 200), `${where}: status ${answer.status()}`)
    const h = answer.headers()
    for (const name of ['content-security-policy', 'strict-transport-security', 'x-content-type-options', 'x-frame-options', 'referrer-policy', 'permissions-policy', 'cross-origin-opener-policy']) must(h[name], `${where}: no ${name}`)
    must(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${where}: scrolls sideways`)
    must(await page.locator('h1').count() === 1, `${where}: not one h1`)
    const title = await page.title(), text = await page.locator('meta[name=description]').getAttribute('content')
    must(title.length <= 60 && text.length <= 165, `${where}: title ${title.length}, description ${text.length}`)
    for (const json of await page.locator('script[type="application/ld+json"]').allTextContents()) JSON.parse(json)
    const steps = path === '/' ? [0, .1, .2, .3, .42, .55] : [0]
    for (const step of steps) {
      await page.evaluate((s) => scrollTo(0, s * document.body.scrollHeight), step)
      await page.waitForTimeout(350)
      if (pictures) await page.screenshot({ path: `${pictures}/${width}-${path === '/' ? 'home' : path.slice(1)}-${Math.round(step * 100)}.png` })
    }
    const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
    for (const v of violations) problems.push(`${where}: ${v.id} ${v.nodes.slice(0, 3).map((n) => n.target).join(', ')}`)
    if (width === 1360) for (const link of new Set(await page.locator('a[href], img[src], link[href]').evaluateAll((all) => all.map((a) => a.href || a.src)))) {
      if (!link.startsWith(address) || link.startsWith(`${address}/no-such-page`) || link === `${address}/demo`) continue
      const [to, id] = link.split('#')
      const got = await page.request.get(to)
      must(got.ok(), `${where}: broken ${link}`)
      if (id) must((await got.text()).includes(`id="${id}"`), `${where}: no place ${link}`)
    }
  }
}))
for (const path of ['/robots.txt', '/sitemap.xml', '/.well-known/security.txt', '/images/share.jpg']) must((await fetch(address + path)).ok, `no ${path}`)
const demo = await fetch(`${address}/demo`, { redirect: 'manual' })
must(demo.status === 302 && demo.headers.get('location').startsWith('https://'), '/demo leads nowhere')
await browser.close()
console.log(problems.length ? [...new Set(problems)].join('\n') : 'The website is fine.')
process.exitCode = problems.length ? 1 : 0
