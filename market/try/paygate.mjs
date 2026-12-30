// Imitates Paygate and eSewa, for development, tests and the public practice version. No money moves, and it asks for no card.
// It knows only what the marketplace uses: starting a payment, its page, and what became of it.
import { createHmac } from 'node:crypto'
import { createServer } from 'node:http'

const port = Number(process.argv[2] ?? 8087)
// In the public practice version it is a part of the marketplace's own address.
const home = process.env.PRACTICE_PAY_URL ?? `http://127.0.0.1:${port}`
const key = process.env.PRACTICE_PAY_KEY ?? 'for-trying-out-only'
const base = new URL(home).pathname.replace(/\/$/, '')
/** Everybody can call the public one, so it takes only what the marketplace sends, and leads only back there. */
const good = (id, amount, ...backs) => /^[\w-]{1,80}$/.test(id) && /^\d{1,12}(\.\d{1,2})?$/.test(amount) && backs.every((b) => URL.canParse(b) && (!process.env.PRACTICE_PAY_URL || new URL(b).origin === new URL(home).origin))
const payments = new Map()
const known = ({ back, ...payment }) => payment

createServer(async (request, response) => {
  const asked = URL.canParse(request.url, home) ? new URL(request.url, home) : new URL(home)
  const pathname = asked.pathname.startsWith(`${base}/`) ? asked.pathname.slice(base.length) : ''
  const send = (status, body, type = 'application/json') => response.writeHead(status, { 'Content-Type': `${type}; charset=utf-8` }).end(type === 'text/html' ? body : JSON.stringify(body))
  let text = ''
  for await (const part of request) if ((text += part).length > 20000) return send(413, {})
  if (pathname.startsWith('/v1/')) {
    if (request.headers.authorization !== `Api-Key ${key}`) return send(403, {})
    if (request.method === 'POST') {
      const sent = JSON.parse(text)
      const reference_id = `TRY-${payments.size + 1}-${sent.source_reference.slice(0, 8)}`
      if (!good(reference_id, sent.amount, sent.return_url)) return send(400, {})
      payments.set(reference_id, { reference_id, source_reference: sent.source_reference, amount: sent.amount, currency: 'NPR', status: 'CREATED', payment_url: `${home}/pay/${reference_id}`, back: sent.return_url })
      return send(201, known(payments.get(reference_id)))
    }
    const one = payments.get(pathname.split('/')[3])
    return one ? send(200, known(one)) : send(404, {})
  }
  // eSewa: the browser brings a signed form, and later the marketplace asks for the result.
  if (pathname === '/main/v2/form') {
    const form = Object.fromEntries(new URLSearchParams(text))
    const signed = form.signed_field_names?.split(',').map((n) => `${n}=${form[n]}`).join(',')
    if (form.signature !== createHmac('sha256', key).update(signed).digest('base64') || !good(form.transaction_uuid, form.total_amount, form.success_url, form.failure_url)) return send(400, 'Wrong signature', 'text/html')
    payments.set(form.transaction_uuid, { reference_id: form.transaction_uuid, amount: form.total_amount, status: 'PENDING', back: form.success_url, failed: form.failure_url, esewa: true })
    return response.writeHead(303, { Location: `${home}/pay/${form.transaction_uuid}` }).end()
  }
  if (pathname === '/transaction/status/') {
    const q = asked.searchParams
    const one = payments.get(q.get('transaction_uuid'))
    return send(200, { product_code: q.get('product_code'), transaction_uuid: q.get('transaction_uuid'), total_amount: Number(q.get('total_amount')), status: one?.amount === q.get('total_amount') ? { SUCCESS: 'COMPLETE', FAILED: 'CANCELED' }[one.status] ?? 'PENDING' : 'NOT_FOUND' })
  }
  const [, , id, what] = pathname.split('/')
  const one = payments.get(id)
  if (!one) return send(404, 'Not found', 'text/html')
  if (request.method === 'POST') {
    if (what !== 'later') one.status = what === 'pay' ? 'SUCCESS' : 'FAILED'
    if (one.esewa) {
      const data = Buffer.from(JSON.stringify({ transaction_uuid: id, status: 'COMPLETE' })).toString('base64')
      return response.writeHead(303, { Location: what === 'pay' ? `${one.back}?data=${encodeURIComponent(data)}` : one.failed }).end()
    }
    const back = new URL(one.back)
    back.search = String(new URLSearchParams({ reference_id: id, source_reference: one.source_reference, status: what === 'pay' ? 'success' : 'failure', amount: one.amount }))
    return response.writeHead(303, { Location: String(back) }).end()
  }
  send(200, `<!doctype html><html lang="en"><meta name="viewport" content="width=device-width"><title>Practice payment</title><body style="font-family: sans-serif; max-width: 30rem; margin: 3rem auto; padding: 0 1rem"><h1>Practice payment${one.esewa ? ' with eSewa' : ''}</h1><p>This only imitates the payment service. No money moves.</p><p>Amount: NPR ${one.amount}</p>${[['pay', 'Pay'], ['cancel', 'Cancel'], ['later', 'Leave without a result']].map(([a, words]) => `<form method="post" action="${base}/pay/${id}/${a}"><p><button>${words}</button></p></form>`).join('')}</body></html>`, 'text/html')
}).listen(port, process.env.PRACTICE_PAY_URL ? '0.0.0.0' : '127.0.0.1')
