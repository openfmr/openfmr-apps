import { languages } from '../text'

// Only administrators need these words, so they come with the editor and not with the first screen.
const en = {
  'dashboard.you': 'You are: {role}. Your own start page is the one for {role}.',
  'dashboard.changedFor': 'The start page changed for: {roles}.',
  'dashboard.notYours': 'Your own is still the same, because you are: {role}.',
} satisfies Record<`dashboard.${string}`, string>

const ar: typeof en = {
  'dashboard.you': 'أنت: {role}. صفحة البداية الخاصة بك هي المحددة لـ: {role}.',
  'dashboard.changedFor': 'تغيّرت صفحة البداية لـ: {roles}.',
  'dashboard.notYours': 'صفحتك ما زالت كما هي، لأنك: {role}.',
}

Object.assign(languages.en!.messages, en)
Object.assign(languages.ar!.messages, ar)
