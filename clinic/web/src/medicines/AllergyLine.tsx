import { Button, formatDateTime, Problem, Status, useText } from '@openfmr/kit'
import { allergiesOf, reload, useShared, type Allergy, type Known } from './shared'
import '../visits/visits.css'
import './text'

/** The name of an allergy. One that another program recorded without words must still be seen. */
export function useAllergyName() {
  const { t } = useText()
  return (a: Pick<Allergy, 'to'> | undefined) => a?.to || t('medicines.unnamed')
}

export function Danger({ of: { severity, certain } }: { of: Allergy }) {
  const { t } = useText()
  return (
    <>
      {severity && severity !== 'low' && <> <Status kind={severity === 'high' ? 'bad' : 'warn'}>{t(`medicines.severity.${severity}`)}</Status></>}
      {certain === false && <> <Status kind="warn">{t('medicines.notCertain')}</Status></>}
    </>
  )
}

const isRefused = (error: unknown) => error instanceof Problem && error.code === 'not_allowed'

/** Why nothing can be said about allergies. It must never look as if there were none. */
export function Unread({ error, patientId }: { error: unknown; patientId: string }) {
  const { t } = useText()
  const refused = isRefused(error)
  return (
    <div className="notice" role="alert">
      <p>{t(refused ? 'medicines.allergiesRefused' : 'medicines.allergiesUnread')}</p>
      {!refused && <Button kind="other" onClick={() => reload(allergiesOf(patientId))}>{t('tryAgain')}</Button>}
    </div>
  )
}

/** Who and when, in one line. */
export function Who({ by, at }: { by?: string; at?: string }) {
  const { language } = useText()
  return <>{[at && formatDateTime(at, language), by].filter(Boolean).map((x, i) => <span key={i}>{i > 0 && ' · '}<bdi>{x}</bdi></span>)}</>
}

/** All that the patient has now, in short, for wherever somebody prescribes or reads. */
export function AllergyLine({ patientId }: { patientId: string }) {
  const { t } = useText()
  const nameOf = useAllergyName()
  const { value, error } = useShared<Known>(allergiesOf(patientId))
  // The panel at the top of the same screen has the alert, and the way to try again.
  if (error !== undefined) return <p className="mistake">{t(isRefused(error) ? 'medicines.allergiesRefused' : 'medicines.allergiesUnread')}</p>
  if (!value) return <p>{t('loading')}</p>
  const now = value.allergies.filter((a) => a.state !== 'over')
  return (
    <div>
      <strong>{t('medicines.allergies')}:</strong>{' '}
      {value.state === 'none' ? <>{t('medicines.none')} <span className="hint"><Who at={value.asked?.recorded} by={value.asked?.by} /></span></>
        : value.state === 'not_asked' ? <Status kind="warn">{t('medicines.notAsked')}</Status>
        : now.length ? now.map((a, i) => <span key={a.id}>{i > 0 && ' · '}<bdi>{nameOf(a)}</bdi>{a.reaction && <> (<bdi>{a.reaction}</bdi>)</>}<Danger of={a} /></span>)
        : t('medicines.onlyOver')}
    </div>
  )
}
