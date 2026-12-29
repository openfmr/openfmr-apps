const en = {
  'patients.title': 'Patients',
  'patients.find': 'Find a patient',
  'patients.hint': 'Type a name, or the start of one',
  'patients.none': 'No patients yet',
  'patients.noneFound': 'Nobody found with this name',
  'patients.noneFoundHelp': 'Check the spelling, or type only the first letters.',
  'patients.list': 'Patients found',
  'patients.more': 'Show more',
  'patients.noName': 'No name recorded',
  'patients.name': 'Name',
  'patients.birthDate': 'Birth date',
  'patients.gender': 'Gender',
  'patients.new': 'New patient',
  'patients.one': 'Patient',
  'patients.edit': 'Change details',
} satisfies Record<`patients.${string}`, string>

const ar: typeof en = {
  'patients.title': 'المرضى',
  'patients.find': 'ابحث عن مريض',
  'patients.hint': 'اكتب الاسم أو بدايته',
  'patients.none': 'لا يوجد مرضى بعد',
  'patients.noneFound': 'لم يُعثر على أحد بهذا الاسم',
  'patients.noneFoundHelp': 'تحقق من الكتابة، أو اكتب الأحرف الأولى فقط.',
  'patients.list': 'المرضى الذين عُثر عليهم',
  'patients.more': 'عرض المزيد',
  'patients.noName': 'لا يوجد اسم مسجل',
  'patients.name': 'الاسم',
  'patients.birthDate': 'تاريخ الميلاد',
  'patients.gender': 'الجنس',
  'patients.new': 'مريض جديد',
  'patients.one': 'المريض',
  'patients.edit': 'تغيير البيانات',
}

export const patients = { en, ar }
