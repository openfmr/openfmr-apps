import { useText } from '@openfmr/kit'

// These words load with the summary, because what everybody loads first is nearly full.
const en = {
  title: 'Summary',
  vitals: 'Last vital signs',
  diagnoses: 'Diagnoses',
  notes: 'Last notes',
  limits: 'Allergies and medicines are not shown here. That doesn’t mean that there are none.',
  nothing: 'Nothing recorded',
  refused: 'You are not allowed to see this.',
  measured: 'Measurement',
  last: 'Last',
  before: 'Before',
  diagnosis: 'Diagnosis',
  recorded: 'Recorded',
  times: 'Recorded {count} times, last:',
  over: 'In the past',
  unsure: 'Not certain',
  noDate: 'Date not recorded',
  moreDiagnoses: 'Only the diagnoses that were recorded last are included. There are older ones.',
  moreNotes: 'There are more notes than these.',
  undated: 'There are more values, without a date.',
  unread: 'Something else is recorded here that this app can’t show.',
  partial: 'There are too many records to look at all of them. Newer ones may be missing here.',
  cut: 'This is only the beginning.',
  whole: 'Read all of it',
}

const ar: typeof en = {
  title: 'الملخص',
  vitals: 'آخر العلامات الحيوية',
  diagnoses: 'التشخيصات',
  notes: 'آخر الملاحظات',
  limits: 'لا تظهر هنا الحساسية ولا الأدوية. وهذا لا يعني عدم وجودها.',
  nothing: 'لم يُسجَّل شيء',
  refused: 'لا يُسمح لك برؤية هذا.',
  measured: 'القياس',
  last: 'الأخيرة',
  before: 'السابقة',
  diagnosis: 'التشخيص',
  recorded: 'سُجّل',
  times: 'عدد مرات التسجيل: {count}، آخرها:',
  over: 'في الماضي',
  unsure: 'غير مؤكد',
  noDate: 'لم يُسجَّل التاريخ',
  moreDiagnoses: 'لا يشمل هذا إلا آخر التشخيصات المسجلة. وهناك تشخيصات أقدم.',
  moreNotes: 'هناك ملاحظات أخرى غير هذه.',
  undated: 'هناك قيم أخرى بلا تاريخ.',
  unread: 'سُجّل هنا شيء آخر لا يستطيع هذا التطبيق عرضه.',
  partial: 'السجلات أكثر من أن تُفحص كلها. قد تكون هنا سجلات أحدث ناقصة.',
  cut: 'هذه البداية فقط.',
  whole: 'اقرأها كاملة',
}

const words: Record<string, typeof en> = { en, ar }
export type Word = keyof typeof en

export function useWords() {
  const { t, language } = useText()
  // t shows a text that is no key as it is, with its values filled in.
  return (word: Word, values?: Record<string, string | number>) => t((words[language] ?? en)[word], values)
}
