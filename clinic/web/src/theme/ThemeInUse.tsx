import { useLook } from '@openfmr/kit'
import { useEffect } from 'react'
import { useSetups } from '../setup/InUse'

/** Shows a new look at once, without opening the app again. */
export function ThemeInUse() {
  const { refresh } = useLook()
  const { theme } = useSetups().setups
  useEffect(() => void refresh(), [refresh, theme?.version, theme?.problem])
  return null
}
