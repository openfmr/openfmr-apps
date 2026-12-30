// Imitates the payment service, for development and tests. No money moves, and it asks for no card.
// It knows only what the marketplace uses: starting a payment, its page, and what became of it.
import { createServer } from 'node:http'

const port = Number(process.argv[2] ?? 8087)
const home = `http://127.0.0.1:${port}`
const payments = new Map()
const known = ({ back, ...payment }) => payment

createServer(async (request, response) => {
  const { pathname } = new URL(request.url, home)
  const send = (status, body, type = 'application/json') => response.writeHead(status, { 'Content-Type': `${type}; charset=utf-8` }).end(type === 'text/html' ? body : JSON.stringify(body))
  let text = ''
  for await (const part of request) text += part
  if (pathname.startsWith('/v1/')) {
    if (request.headers.authorization !== 'Api-Key for-trying-out-only') return send(403, {})
    if (request.method === 'POST') {
      const sent = JSON.parse(text)
      const reference_id = `TRY-${payments.size + 1}-${sent.source_reference.slice(0, 8)}`
      payments.set(reference_id, { reference_id, source_reference: sent.source_reference, amount: sent.amount, currency: 'NPR', status: 'CREATED', payment_url: `${home}/pay/${reference_id}`, back: sent.return_url })
      return send(201, known(payments.get(reference_id)))
    }
    const one = payments.get(pathname.split('/')[3])
    return one ? send(200, known(one)) : send(404, {})
  }
  const [, , id, what] = pathname.split('/')
  const one = payments.get(id)
  if (!one) return send(404, 'Not found', 'text/html')
  if (request.method === 'POST') {
    if (what !== 'later') one.status = what === 'pay' ? 'SUCCESS' : 'FAILED'
    const back = new URL(one.back)
    back.search = String(new URLSearchParams({ reference_id: id, source_reference: one.source_reference, status: what === 'pay' ? 'success' : 'failure', amount: one.amount }))
    return response.writeHead(303, { Location: String(back) }).end()
  }
  send(200, `<!doctype html><html lang="en"><meta name="viewport" content="width=device-width"><title>Practice payment</title><body style="font-family: sans-serif; max-width: 30rem; margin: 3rem auto; padding: 0 1rem"><h1>Practice payment</h1><p>This only imitates the payment service. No money moves.</p><p>Amount: NPR ${one.amount}</p>${[['pay', 'Pay'], ['cancel', 'Cancel'], ['later', 'Leave without a result']].map(([a, words]) => `<form method="post" action="/pay/${id}/${a}"><p><button>${words}</button></p></form>`).join('')}</body></html>`, 'text/html')
}).listen(port, '127.0.0.1')
