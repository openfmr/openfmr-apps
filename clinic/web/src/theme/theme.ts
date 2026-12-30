import { later, type Density, type Look, type Mode } from '@openfmr/kit'
import type { Kind } from '../setup/setups'

/** What a clinic chose for its look. It names only what differs from the theme folder of the server. */
export type ThemeSetup = {
  name?: string
  /** A picture in base64. In lists of earlier versions it is empty, if there is one. */
  logo?: string
  mode?: Mode
  density?: Density
  navigation?: Look['navigation']
  font?: string
  textSize?: number
  corner?: number
  light?: Record<string, string>
  dark?: Record<string, string>
}

export const theme: Kind<ThemeSetup> = {
  name: 'theme',
  recordType: 'Basic',
  title: 'theme.title',
  usual: {},
  shared: { own: ['name', 'logo'] },
  starts: [
    { label: 'theme.start.usual', setup: {} },
    { label: 'theme.start.dark', setup: { mode: 'dark' } },
    { label: 'theme.start.large', setup: { density: 'roomy', textSize: 115 } },
  ],
  Editor: later(() => import('./ThemeEditor')),
  summary: ({ name, logo, light, dark, ...others }, t) => {
    const colours = Object.keys({ ...light }).length + Object.keys({ ...dark }).length
    const parts = [name, logo !== undefined && t('theme.withLogo'), colours && t('theme.colourCount', { count: colours }), Object.keys(others).length && t('theme.withLayout')]
    return parts.filter(Boolean).join(' · ') || t('theme.start.usual')
  },
}
