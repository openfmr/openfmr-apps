import { languages } from '../text'

// These come with the screens that use them, not with the first one.
const en = {
  'medicines.allergies': 'Allergies',
  'medicines.notKept': 'Allergies can’t be recorded here yet. Ask the patient.',
} satisfies Record<`medicines.${string}`, string>

const ar: typeof en = {
  'medicines.allergies': 'الحساسية',
  'medicines.notKept': 'لا يمكن تسجيل الحساسية هنا بعد. اسأل المريض.',
}

Object.assign(languages.en!.messages, en)
Object.assign(languages.ar!.messages, ar)
