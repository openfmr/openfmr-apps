import { languages } from '../text'

// Only administrators need these words, so they come with the list and not with the first screen.
const en = {
  'setup.what': 'What',
  'setup.now': 'Now in use',
  'setup.now.own': 'The clinic’s own',
  'setup.now.usual': 'The usual one',
  'setup.now.problem': 'Needs attention',
  'setup.first': 'Before you can book patients',
  'setup.first.who': 'Say who can be booked',
  'setup.first.whoHint': 'Add a person, or open one, and tick “Can be booked for appointments”.',
  'setup.first.zone': 'Choose the time zone',
  'setup.first.zoneHint': 'Check the opening hours too, then press “Switch on”.',
  'setup.first.book': 'Book the first patient',
  'setup.first.done': 'Done',
  'setup.how': 'Open one, change it, then press “Switch on”. Before that, nothing changes for the clinic.',
  'setup.elsewhere': 'Most of them can also start from the marketplace or from a file.',
  'setup.draft.waits': 'A draft is not switched on yet',
  'setup.draft.unknown': 'Can’t say whether there is a draft',
  'setup.about.patient-form': 'What is asked when a patient is added or changed.',
  'setup.about.visit-form': 'Which vital signs are measured in a visit, and your own questions.',
  'setup.about.workflow': 'What is done in a visit, in which order, and what can’t be left out.',
  'setup.about.appointments': 'Opening hours, closed days, how long an appointment takes, and the time zone.',
  'setup.about.dashboard': 'What each person sees first when they open the program.',
  'setup.about.theme': 'How the program looks for everybody.',
} satisfies Record<`setup.${string}`, string>

const ar: typeof en = {
  'setup.what': 'العنصر',
  'setup.now': 'المستخدم الآن',
  'setup.now.own': 'الخاص بالعيادة',
  'setup.now.usual': 'المعتاد',
  'setup.now.problem': 'يحتاج إلى انتباه',
  'setup.first': 'قبل أن تتمكنوا من حجز المواعيد',
  'setup.first.who': 'حدد من يمكن حجز مواعيد معه',
  'setup.first.whoHint': 'أضف شخصًا أو افتح أحدهم، وحدد «يمكن حجز مواعيد معه».',
  'setup.first.zone': 'اختر المنطقة الزمنية',
  'setup.first.zoneHint': 'تحقق من ساعات العمل أيضًا، ثم اضغط «تفعيل».',
  'setup.first.book': 'احجز لأول مريض',
  'setup.first.done': 'تم',
  'setup.how': 'افتح أحدها وغيّره، ثم اضغط «تفعيل». قبل ذلك لا يتغير شيء في العيادة.',
  'setup.elsewhere': 'يمكن لمعظمها أن يبدأ أيضًا من المتجر أو من ملف.',
  'setup.draft.waits': 'توجد مسودة لم تُفعَّل بعد',
  'setup.draft.unknown': 'لا يمكن معرفة ما إذا كانت هناك مسودة',
  'setup.about.patient-form': 'ما يُسأل عنه عند إضافة مريض أو تغيير بياناته.',
  'setup.about.visit-form': 'العلامات الحيوية التي تُقاس في الزيارة، وأسئلتكم الخاصة.',
  'setup.about.workflow': 'ما يتم في الزيارة، وبأي ترتيب، وما لا يمكن تركه.',
  'setup.about.appointments': 'ساعات العمل وأيام الإغلاق ومدة الموعد والمنطقة الزمنية.',
  'setup.about.dashboard': 'ما يراه كل شخص أولًا عند فتح البرنامج.',
  'setup.about.theme': 'شكل البرنامج للجميع.',
}

Object.assign(languages.en!.messages, en)
Object.assign(languages.ar!.messages, ar)
