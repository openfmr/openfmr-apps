import { languages } from '../text'

// These come with the screens that use them, not with the first one.
const en = {
  'staff.title': 'Who works here',
} satisfies Record<`staff.${string}`, string>

const ar: typeof en = {
  'staff.title': 'العاملون هنا',
}

Object.assign(languages.en!.messages, en)
Object.assign(languages.ar!.messages, ar)
