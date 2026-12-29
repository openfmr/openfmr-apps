import type { Details } from './details'

/** What a form knows about one patient. */
export type Draft = {
  id: string
  version?: string // absent while registering
  before: Details // as it was read
  typed: Details
  sent: Details[] // what was sent so far to register, in case an answer got lost
}
