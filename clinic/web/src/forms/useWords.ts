import { useText } from '@openfmr/kit'
import type { Label } from './fields'

/** Turns a label into words of the current language, or of another one if the clinic wrote none in this. */
export function useWords() {
  const { t, language, languages } = useText()
  return (label: Label) => {
    if (typeof label === 'string') return t(label)
    const other = languages.map((l) => l.code).find((code) => label[code]) ?? Object.keys(label)[0] ?? ''
    // Invisible marks keep the direction of the other language to itself.
    return label[language] ?? (label[other] ? `\u2068${label[other]}\u2069` : '')
  }
}
