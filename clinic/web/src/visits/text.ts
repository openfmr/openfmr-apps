const en = {
  'visits.title': 'Visits',
  'visits.one': 'Visit',
} satisfies Record<`visits.${string}`, string>

const ar: typeof en = {
  'visits.title': 'الزيارات',
  'visits.one': 'الزيارة',
}

export const visits = { en, ar }
