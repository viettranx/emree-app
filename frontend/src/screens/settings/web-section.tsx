import { Loading, LoadFailed } from '../../components/call-state';
import { Card } from '../../components/card';
import { Segmented } from '../../components/segmented';
import { SettingRow } from '../../components/setting-row';
import { Switch } from '../../components/switch';
import { useSettings } from '../../lib/settings-context';
import { t } from '../../lib/translate';
import { useWebAccess } from '../../lib/use-web-access';
import { WebAdvanced } from './web-advanced';
import { WebSites } from './web-sites';

const UNKNOWN_SITES = ['ask', 'refuse'] as const;

export function WebSection() {
  const { state, save, reload } = useSettings();
  const { state: access, reload: reloadAccess } = useWebAccess();
  if (state.status === 'loading' || access.status === 'loading') return <Loading />;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={reload} />;
  if (access.status === 'failed') return <LoadFailed message={access.message} onRetry={reloadAccess} />;
  const values = state.data;
  return (
    <>
      <Card>
        <SettingRow title={t('sites.enabled')} hint={t('sites.enabled_hint')}>
          <Switch label={t('sites.enabled')} checked={values['web.enabled'] === true} onChange={(on) => void save('web.enabled', on)} />
        </SettingRow>
        <SettingRow title={t('sites.on_in_new_chats')}>
          <Switch label={t('sites.on_in_new_chats')} checked={values['web.on_in_new_chats'] === true} onChange={(on) => void save('web.on_in_new_chats', on)} />
        </SettingRow>
        <SettingRow title={t('sites.unknown')}>
          <Segmented
            label={t('sites.unknown')}
            options={UNKNOWN_SITES.map((value) => ({ value, label: t(`sites.unknown_${value}`) }))}
            value={values['web.unknown_sites'] === 'refuse' ? 'refuse' : 'ask'}
            onChange={(value) => void save('web.unknown_sites', value)}
          />
        </SettingRow>
      </Card>
      <WebSites access={access.data} asks={values['web.unknown_sites'] !== 'refuse'} />
      <WebAdvanced sources={access.data.sources} values={values} onSave={(key, value) => void save(key, value)} />
    </>
  );
}
