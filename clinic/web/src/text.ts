import type { Languages } from '@openfmr/kit'
import { patients } from './patients/text'
import { visits } from './visits/text'

// Texts that every area uses. Each area keeps its own in a text.ts in its folder, and
// starts its keys with its name. The other languages must have the same keys as English.
const en = {
  app: 'OpenFMR Clinic',
  practiceOnly: 'Practice version. Use made-up people only, never real patients.',
  language: 'Language',
  tryAgain: 'Try again',
  loading: 'Loading…',
  skip: 'Skip to the content',
  'login.title': 'Welcome',
  'login.practice': 'This is a place to practise. You don’t need a password.',
  'login.start': 'Start practising',
  logout: 'Log out',
  'gender.male': 'Male',
  'gender.female': 'Female',
  'gender.other': 'Other',
  'gender.unknown': 'Unknown',
  'notFound.title': 'This page does not exist',
  'notFound.back': 'Go to patients',
  'problem.offline': 'There is no connection. Check your internet, then try again.',
  'problem.engine_unreachable': 'The patient records can’t be reached right now. Try again in a moment. If it goes on, tell the person who looks after your system.',
  'problem.login_needed': 'You were logged out. Please log in again.',
  'problem.not_allowed': 'You are not allowed to do this. Ask your administrator if you need it.',
  'problem.not_found': 'This could not be found.',
  'problem.changed_by_someone_else': 'Someone else changed this while you had it open. Look at the newest version first.',
  'problem.internal': 'Something went wrong. Please try again.',
  soon: 'This is not built yet.',
  'field.invalid': 'Please check this.',
  'problem.invalid': 'Something needs to be corrected before this can be saved.',
  'problem.bad_request': 'Something went wrong. Please try again.',
}

const ar: typeof en = {
  app: 'عيادة OpenFMR',
  practiceOnly: 'نسخة للتدريب. استخدم أشخاصًا وهميين فقط، ولا تُدخل مرضى حقيقيين أبدًا.',
  language: 'اللغة',
  tryAgain: 'حاول مرة أخرى',
  loading: 'جارٍ التحميل…',
  skip: 'انتقل إلى المحتوى',
  'login.title': 'مرحبًا',
  'login.practice': 'هذا مكان للتدريب. لا تحتاج إلى كلمة مرور.',
  'login.start': 'ابدأ التدريب',
  logout: 'تسجيل الخروج',
  'gender.male': 'ذكر',
  'gender.female': 'أنثى',
  'gender.other': 'آخر',
  'gender.unknown': 'غير معروف',
  'notFound.title': 'هذه الصفحة غير موجودة',
  'notFound.back': 'اذهب إلى المرضى',
  'problem.offline': 'لا يوجد اتصال. تحقق من الإنترنت ثم حاول مرة أخرى.',
  'problem.engine_unreachable': 'لا يمكن الوصول إلى سجلات المرضى الآن. حاول بعد قليل. إذا استمرت المشكلة، فأخبر المسؤول عن النظام.',
  'problem.login_needed': 'تم تسجيل خروجك. يرجى تسجيل الدخول من جديد.',
  'problem.not_allowed': 'لا يُسمح لك بهذا. اسأل المدير إذا كنت تحتاج إليه.',
  'problem.not_found': 'لم يُعثر على هذا.',
  'problem.changed_by_someone_else': 'غيّر شخص آخر هذا السجل أثناء فتحه لديك. اطّلع على أحدث نسخة أولًا.',
  'problem.internal': 'حدث خطأ ما. يرجى المحاولة مرة أخرى.',
  soon: 'لم يُبنَ هذا بعد.',
  'field.invalid': 'يرجى التحقق من هذا.',
  'problem.invalid': 'يجب تصحيح شيء ما قبل الحفظ.',
  'problem.bad_request': 'حدث خطأ ما. يرجى المحاولة مرة أخرى.',
}

export const languages: Languages<Record<string, string>> = {
  en: { name: 'English', messages: { ...en, ...patients.en, ...visits.en } },
  ar: { name: 'العربية', messages: { ...ar, ...patients.ar, ...visits.ar } },
}
