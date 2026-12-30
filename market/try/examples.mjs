// Puts made-up things into an empty marketplace on this computer, the way that people would.
const home = process.argv[2] ?? 'http://127.0.0.1:8089'

async function as(who) {
  const login = await fetch(`${home}/api/login/practice`, { method: 'POST', body: JSON.stringify({ as: who }) })
  const Cookie = login.headers.get('set-cookie').split(';')[0]
  return async (method, path, body) => {
    const answer = await fetch(home + path, { method, headers: { Cookie }, body: body && JSON.stringify(body) })
    if (!answer.ok) throw new Error(`${method} ${path}: ${answer.status} ${await answer.text()}`)
    return answer.json()
  }
}
const cora = await as('contributor')
const sol = await as('second')
const admin = await as('admin')
if ((await admin('GET', '/api/market/admin')).items.length) process.exit(0)

await cora('PUT', '/api/market/me', { name: 'Cora Contributor (made up)', about: 'Makes calm looks and short forms.', contact: 'cora@example.org', agreed: true })
await sol('PUT', '/api/market/me', { name: 'Second Studio (made up)', about: '', contact: 'studio@example.org', agreed: true })
const { releases } = await cora('GET', '/api/market/me')
const words = (en) => ({ en })
const things = [
  [cora, 'theme', 'Evening', 'A dark look that is easy on the eyes in a dim room.', 'For clinics that are open late.', 0, { mode: 'dark', density: 'roomy' }],
  [cora, 'patient-form', 'Very short registration', 'Only names and a phone number, for a busy reception.', '', 0, { fields: [{ id: 'givenName' }, { id: 'familyName' }, { id: 'phone', required: true }, { id: 'birthDate', hidden: true }, { id: 'gender', hidden: true }, { id: 'address', hidden: true }] }],
  [sol, 'workflow', 'Nurse, then doctor', 'The nurse measures and asks first. The doctor goes on from there.', 'Two steps, for clinics where a nurse sees every patient first.', 50000, { types: [{ id: 'visit', steps: [{ id: 'nurse', names: words('Nurse'), parts: ['vitals', 'notes'], role: 'nurse', required: true }, { id: 'doctor', names: words('Doctor'), parts: ['notes', 'diagnoses', 'prescriptions'], role: 'doctor' }] }] }],
  [sol, 'theme', 'Large and clear', 'Larger text and more space, for tired eyes and small screens.', '', 25000, { density: 'roomy', textSize: 115 }],
]
for (const [who, kind, name, summary, about, price, setup] of things) await who('POST', '/api/market/mine', { kind, name, summary, about, notes: 'The first version.', price, setup, label: '1.0', build: 1, from: setup.textSize ? releases.at(-2) : releases[0], to: releases.at(-1) }) // the oldest knows no text size
// Each is tested first, one after the other.
for (let i = 0; (await admin('GET', '/api/market/admin')).sums.testing && i < 300; i++) await new Promise((done) => setTimeout(done, 200))
for (const { id, number } of (await admin('GET', '/api/market/admin')).waiting) await admin('POST', `/api/market/admin/versions/${id}/${number}`, { approve: true, why: '' })
await sol('POST', '/api/market/mine', { kind: 'theme', name: 'Waiting for its review', summary: 'Shows how a review looks to the people behind the marketplace.', about: '', notes: 'The first version.', price: 0, setup: { density: 'compact' }, label: '1.0', build: 1, from: releases[0], to: releases.at(-1) })
console.log('The marketplace holds made-up examples now.')
