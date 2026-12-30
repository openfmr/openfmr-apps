const en = {
  'appointments.title': 'Appointments',
} satisfies Record<`appointments.${string}`, string>

const ar: typeof en = {
  'appointments.title': 'المواعيد',
}

export const appointments = { en, ar }
