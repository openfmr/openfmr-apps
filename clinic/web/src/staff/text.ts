import { languages } from '../text'

// These come with the screens that use them, not with the first one.
const en = {
  'staff.title': 'Who works here',
  'staff.about': 'What somebody may do comes from the login server, not from this list.',
  'staff.add': 'Add a person',
  'staff.change': 'Change a person',
  'staff.person': 'Person',
  'staff.nobody': 'Nobody yet',
  'staff.name': 'Name',
  'staff.nameNeeded': 'Type a name.',
  'staff.work': 'What they do',
  'staff.workHint': 'In your own words, such as “Midwife”.',
  'staff.bookable': 'Can be booked for appointments',
  'staff.login': 'Login code',
  'staff.loginHint': 'People without one see it after they log in, and give it to you.',
  'staff.left': 'No longer works here',
  'staff.leftHint': 'Nobody can choose this person any more. What they recorded keeps their name. Also end their login at the login server, or they can still get in.',
  'staff.yes': 'Yes',
  'staff.no': 'No',
  'staff.save': 'Save',
  'staff.cancel': 'Cancel',
  'staff.leave': 'You have not saved. Leave and lose what you typed?',
} satisfies Record<`staff.${string}`, string>

const ar: typeof en = {
  'staff.title': 'العاملون هنا',
  'staff.about': 'ما يُسمح به لكل شخص يأتي من خادم الدخول، وليس من هذه القائمة.',
  'staff.add': 'إضافة شخص',
  'staff.change': 'تغيير بيانات شخص',
  'staff.person': 'الشخص',
  'staff.nobody': 'لا أحد بعد',
  'staff.name': 'الاسم',
  'staff.nameNeeded': 'اكتب اسمًا.',
  'staff.work': 'ما يقوم به',
  'staff.workHint': 'بكلماتك، مثل «قابلة».',
  'staff.bookable': 'يمكن حجز مواعيد معه',
  'staff.login': 'رمز الدخول',
  'staff.loginHint': 'من ليس لديه رمز يراه بعد تسجيل الدخول ويعطيه لك.',
  'staff.left': 'لم يعد يعمل هنا',
  'staff.leftHint': 'لا يمكن لأحد اختيار هذا الشخص بعد الآن. ويبقى اسمه على ما سجّله. أوقف أيضًا حسابه في خادم الدخول، وإلا فسيظل قادرًا على الدخول.',
  'staff.yes': 'نعم',
  'staff.no': 'لا',
  'staff.save': 'حفظ',
  'staff.cancel': 'إلغاء',
  'staff.leave': 'لم تحفظ. هل تريد المغادرة وفقدان ما كتبته؟',
}

Object.assign(languages.en!.messages, en)
Object.assign(languages.ar!.messages, ar)
