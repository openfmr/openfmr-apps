import { Choice, Page, Panel, useLook, useText, type Density, type Mode } from '@openfmr/kit'

/** What a person chooses for their own screen. It changes nothing for others. */
export function Settings() {
  const { t } = useText()
  const { own, setOwn } = useLook()
  const options = <V extends string>(kind: string, values: V[]) => values.map((v) => ({ value: v, label: t(`${kind}.${v || 'clinic'}`) }))
  return (
    <Page title={t('settings.title')} tab={t('settings.title')}>
      <Panel title={t('settings.screen')}>
        <p className="hint">{t('settings.onlyYou')}</p>
        <Choice<Mode | ''> label={t('settings.mode')} value={own.mode} options={options('mode', ['', 'light', 'dark', 'system'])} onChange={(mode) => setOwn({ mode })} />
        <Choice<Density | ''> label={t('settings.density')} value={own.density} options={options('density', ['', 'compact', 'normal', 'roomy'])} onChange={(density) => setOwn({ density })} />
      </Panel>
    </Page>
  )
}
