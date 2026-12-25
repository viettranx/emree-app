import { useState } from 'react';
import { SystemService } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { Loading, LoadFailed } from '../../components/call-state';
import { Card } from '../../components/card';
import { LanguageSwitch } from '../../components/language-switch';
import { Segmented } from '../../components/segmented';
import { Select } from '../../components/select';
import { SettingRow } from '../../components/setting-row';
import { Spinner } from '../../components/spinner';
import { Switch } from '../../components/switch';
import { useToast } from '../../components/toast';
import { asTheme, THEMES } from '../../lib/apply-theme';
import { messageOf, unwrap } from '../../lib/call';
import { useSettings } from '../../lib/settings-context';
import { AUTO, zoneOptions } from '../../lib/time-zone';
import { t } from '../../lib/translate';
import { useCall } from '../../lib/use-call';
import { useAskBeforeReload } from './use-ask-before-reload';

const loadStartAtLogin = () => unwrap(SystemService.GetStartAtLogin(), false);

export function GeneralSection() {
  const { state, save, reload } = useSettings();
  const askBeforeReload = useAskBeforeReload();
  if (state.status === 'loading') return <Loading />;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={reload} />;
  const zone = String(state.data['app.timezone'] ?? AUTO);
  return (
    <Card>
      <SettingRow title={t('general.language')}><LanguageSwitch ask={askBeforeReload} /></SettingRow>
      <SettingRow title={t('general.time_zone')} hint={t('general.time_zone_hint')}>
        <Select bare label={t('general.time_zone')} options={zoneOptions(zone)} value={zone} onChange={(to) => void save('app.timezone', to)} />
      </SettingRow>
      <SettingRow title={t('general.theme')}>
        <Segmented
          label={t('general.theme')}
          options={THEMES.map((value) => ({ value, label: t(`general.theme_${value}`) }))}
          value={asTheme(state.data['ui.theme'])}
          onChange={(theme) => void save('ui.theme', theme)}
        />
      </SettingRow>
      <StartAtLoginRow />
      <SettingRow title={t('general.cool')} hint={t('general.cool_hint')}>
        <Switch label={t('general.cool')} checked={state.data['power.cool_runs'] === true} onChange={(on) => void save('power.cool_runs', on)} />
      </SettingRow>
    </Card>
  );
}

/** This one lives in the system, not in the settings, and the system may say no. */
function StartAtLoginRow() {
  const toast = useToast();
  const { state, reload, change } = useCall(loadStartAtLogin);
  const [asked, setAsked] = useState<boolean | null>(null);
  const title = t('general.start_at_login');

  const set = async (on: boolean) => {
    if (asked !== null) return;
    setAsked(on);
    try {
      const real = await unwrap(SystemService.SetStartAtLogin(on), false);
      change(() => real);
      if (real !== on) toast(t('general.start_at_login_refused'), 'err');
    } catch (error) {
      toast(messageOf(error), 'err');
    }
    setAsked(null);
  };

  return (
    <SettingRow title={title} hint={state.status === 'failed' ? state.message : undefined}>
      {state.status === 'loading' && <Spinner />}
      {state.status === 'failed' && <Button size="sm" onClick={reload}>{t('common.retry')}</Button>}
      {state.status === 'ready' && <Switch label={title} checked={asked ?? state.data} onChange={(on) => void set(on)} />}
    </SettingRow>
  );
}
