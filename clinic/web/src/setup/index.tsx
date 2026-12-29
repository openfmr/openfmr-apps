import { EditSetup } from './EditSetup'
import { patientForm } from './PatientFormSetup'

export const setupScreen = (path: string) => (path === '/setup/patient-form' ? <EditSetup kind={patientForm} /> : null)

export { Setups, useScreenSetup } from './InUse'

/**
 * Whether to offer the setup at all. The engine decides who may change it; this only leaves out
 * a place that would not work. If the rights are not known, it is offered.
 */
export const maySetUp = (rights?: string, { recordType }: { recordType: string } = patientForm) =>
  !rights || rights.split(' ').some((r) => {
    const [, type, may] = /^(?:system|user)\/(\*|[A-Za-z]+)\.(\*|write|[cruds]+)$/.exec(r) ?? []
    return (type === '*' || type === recordType) && (may === '*' || may === 'write' || !!may?.includes('u'))
  })
