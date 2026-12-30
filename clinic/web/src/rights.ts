/**
 * Whether these rights, the scopes of the login, allow something with a type of record: 'r' to read, 's' to
 * search, 'c' to create, 'u' to change, or several of them. The engine decides; this only leaves out
 * what would not work. If the rights are not known, the answer is yes. The server has the same in `Session.May`.
 */
export function may(rights: string | undefined, what: string, recordType: string) {
  if (!rights) return true
  const allowed = rights.split(' ').map((r) => {
    const [, type, letters] = /^(?:system|user)\/(\*|[A-Za-z]+)\.(\*|read|write|c?r?u?d?s?)$/.exec(r) ?? []
    return type !== '*' && type !== recordType ? '' : ({ '*': 'cruds', read: 'rs', write: 'cud' }[letters!] ?? letters!)
  }).join('')
  return [...what].every((letter) => allowed.includes(letter))
}
