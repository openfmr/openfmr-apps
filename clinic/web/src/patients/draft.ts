import { type Attempt, type Details, detailsOf, isProblem, merge, read, store } from './details'
import type { FieldSetup } from './fields'

/** What a form knows about one patient, and the tries to save it whose answer never came. */
export type Draft = Attempt & { id: string; sent: Attempt[] }

/**
 * Finds out what became of earlier tries, and joins it with what is typed now. It saves nothing:
 * by now those tries are too old for that, so the server only says whether they were done.
 * `foreign` is there if somebody else changed the patient: what the form knew before that.
 */
export async function settle(draft: Draft, setup: FieldSetup[], fields: FieldSetup[]): Promise<{ draft: Draft; foreign?: Details }> {
  const isNew = draft.version === undefined
  let saved
  try {
    saved = await read(draft.id)
  } catch (e) {
    if (isNew && isProblem(e, 'not_found')) return { draft } // nothing arrived
    throw e
  }
  if (saved.version === draft.version) return { draft }
  for (const tried of [...draft.sent].reverse()) {
    try {
      saved = await store(draft.id, tried, fields)
      const now = detailsOf(setup, saved)
      return { draft: { id: draft.id, version: saved.version, before: now, typed: merge(draft.typed, tried.typed, now), sent: [] } }
    } catch (e) {
      if (!isProblem(e, 'changed_by_someone_else')) throw e
    }
  }
  const now = detailsOf(setup, saved)
  const before = isNew ? (draft.sent[0] ?? draft).typed : draft.before
  return { draft: { id: draft.id, version: saved.version, before: now, typed: merge(draft.typed, before, now), sent: [] }, foreign: before }
}
