// Imitates a mail server, for development and tests. It sends nothing on: it keeps the last emails, and
// shows them as JSON at http://127.0.0.1:HTTP-PORT/?to=ADDRESS.   node mail.mjs SMTP-PORT HTTP-PORT
import { createServer as page } from 'node:http'
import { createServer } from 'node:net'

const [smtp, http] = process.argv.slice(2).map(Number)
const mails = []

/** Undoes the encodings of an email, so that a test can read its links. */
const plain = (raw) => raw.split(/\r\n--[^\r\n]+\r\n/).map((part) => {
  const [head, ...rest] = part.split('\r\n\r\n'), body = rest.join('\r\n\r\n')
  if (/encoding: base64/i.test(head)) return Buffer.from(body, 'base64').toString()
  if (!/encoding: quoted-printable/i.test(head)) return body
  return Buffer.from(body.replace(/=\r\n/g, '').replace(/=([0-9A-F]{2})/g, (_, hex) => String.fromCharCode(parseInt(hex, 16))), 'latin1').toString()
}).join('\n')

createServer((socket) => {
  let rest = '', data = false, to = []
  const say = (line) => socket.write(`${line}\r\n`)
  socket.setEncoding('utf8').on('error', () => {})
  say('220 imitation')
  socket.on('data', (chunk) => {
    rest += chunk
    for (;;) {
      if (data) {
        const end = rest.indexOf('\r\n.\r\n')
        if (end < 0) return
        const raw = rest.slice(0, end).replace(/\r\n\.\./g, '\r\n.')
        mails.push({ to, subject: /^Subject: (.*)$/im.exec(raw)?.[1] ?? '', text: plain(raw) })
        if (mails.length > 100) mails.shift()
        rest = rest.slice(end + 5), data = false, to = []
        say('250 kept')
        continue
      }
      const end = rest.indexOf('\r\n')
      if (end < 0) return
      const line = rest.slice(0, end), word = line.slice(0, 4).toUpperCase()
      rest = rest.slice(end + 2)
      if (word === 'RCPT') to.push(/<(.*)>/.exec(line)?.[1].toLowerCase())
      if (word === 'DATA') data = true
      say(word === 'DATA' ? '354 go on' : word === 'QUIT' ? '221 bye' : '250 ok')
    }
  })
}).listen(smtp)

page((request, response) => {
  const to = new URL(request.url, 'http://x').searchParams.get('to')?.toLowerCase()
  response.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' }).end(JSON.stringify(mails.filter((m) => !to || m.to.includes(to))))
}).listen(http)
