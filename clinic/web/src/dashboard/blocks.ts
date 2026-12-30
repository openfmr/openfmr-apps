import type { Role } from '../roles'

// What a clinic decides for each role, as the server keeps it. A block that is not in the list is not shown.
export type Block = { id: string; required?: boolean }
export type DashboardSetup = { roles: Partial<Record<Role, Block[]>>; notice?: string }

/** Every block there is. The names are those of clinic/internal/setup/dashboard.go, the words are `dashboard.block.…`. */
export const blockIds = ['notice', 'find', 'unfinished', 'today', 'appointments', 'recent', 'numbers', 'shortcuts']

const usual = (...ids: string[]): Block[] => [{ id: 'notice', required: true }, { id: 'find' }, ...ids.map((id) => ({ id }))]
export const usualDashboard = {
  roles: {
    staff: usual('appointments', 'today'),
    nurse: usual('unfinished', 'today'),
    doctor: usual('unfinished', 'numbers'),
    administrator: usual(),
  },
} satisfies DashboardSetup

/** Finding a patient always stays, because there is no other list of them. */
export const fixed = (block: Block) => !!block.required || block.id === 'find'

/** The blocks of a role that this version of the app knows. */
export function blocksOf(setup: DashboardSetup | undefined, role: Role): Block[] {
  const known = (setup?.roles[role] ?? usualDashboard.roles[role]).filter((b) => blockIds.includes(b.id))
  return known.some((b) => b.id === 'find') ? known : [...known, { id: 'find' }]
}

export type Placed = Block & { hidden?: boolean }

/** A person's own order: the ids of blocks, with a "-" before the hidden ones. */
export const written = (blocks: Placed[]) => blocks.map((b) => (b.hidden ? '-' : '') + b.id).join(' ')

/** The clinic's blocks as a person arranged them. Blocks that the clinic added since come after the one that they follow there. */
export function arranged(blocks: Block[], own: string): Placed[] {
  const placed = [...new Set(own.split(' '))].flatMap((one): Placed[] => {
    const block = blocks.find((b) => b.id === one.replace('-', ''))
    return block ? [{ ...block, hidden: one.startsWith('-') && !fixed(block) }] : []
  })
  for (const [i, block] of blocks.entries()) {
    if (!placed.some((p) => p.id === block.id)) placed.splice(placed.findIndex((p) => p.id === blocks[i - 1]?.id) + 1, 0, block)
  }
  return placed
}
