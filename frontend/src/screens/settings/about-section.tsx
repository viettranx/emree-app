import { Download, ExternalLink, RefreshCw, RotateCw, X } from 'lucide-react';
import type { AppInfo } from '../../api/localai/internal/api';
import { State } from '../../api/localai/internal/update';
import { BrandMark } from '../../components/brand-mark';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { IconButton } from '../../components/icon-button';
import { ProgressBar } from '../../components/progress-bar';
import { SettingRow } from '../../components/setting-row';
import { Spinner } from '../../components/spinner';
import { Switch } from '../../components/switch';
import { formatBytes } from '../../lib/format';
import { useSettings } from '../../lib/settings-context';
import { t } from '../../lib/translate';
import { useUpdate } from '../../lib/use-update';

/** The version of the app, and a newer one when there is one. */
export function AboutSection({ info }: { info: AppInfo }) {
  const { state, save } = useSettings();
  const update = useUpdate();
  const { now, why } = update;
  return (
    <>
      <Card>
        <div className="flex items-center gap-4">
          <BrandMark size="lg" />
          <div className="min-w-0 flex-1">
            <b className="block text-[17px] font-semibold">{info.name}</b>
            <span className="text-caption text-text-muted">{t('about.version', { version: info.version })}</span>
          </div>
          <Button size="sm" variant="ghost" icon={ExternalLink} onClick={update.openPage}>{t('about.page')}</Button>
        </div>
      </Card>
      {now && (
        <Card>
          <section aria-label={t('update.title')} className="border-b border-border pb-3.5">
            <Newer update={update} system={info.os} />
            {why && <p role="alert" className="mt-2 text-[13px] text-error">{why}</p>}
          </section>
          <div className="pt-3.5">
            <SettingRow title={t('update.auto')} hint={t('update.auto_hint')}>
              <Switch label={t('update.auto')} checked={state.status === 'ready' && state.data['updates.auto_check'] === true} onChange={(on) => void save('updates.auto_check', on)} />
            </SettingRow>
          </div>
        </Card>
      )}
    </>
  );
}

function Newer({ update: { now, checking, checked, check, fetch, stop, install, openPage }, system }: { update: ReturnType<typeof useUpdate>; system: string }) {
  if (!now) return null;
  const { newest: version, state, size, done } = now;
  if (now.trial) return <Line title={t('update.title')} text={t('update.trial')} />;
  if (!version) {
    return (
      <Line title={t('update.title')} text={checked ? t('update.newest') : undefined}>
        <Button icon={checking ? undefined : RefreshCw} disabled={checking} onClick={() => void check()}>{checking && <Spinner />}{t(checking ? 'update.checking' : 'update.check')}</Button>
      </Line>
    );
  }
  const title = t('update.there', { version });
  if (!now.itself) return <Line title={title} text={t('update.by_hand')}><Button variant="primary" icon={ExternalLink} onClick={openPage}>{t('update.open_page')}</Button></Line>;
  if (state === State.Fetching) {
    return (
      <Line title={title} below={
        <div className="mt-2 flex items-center gap-3">
          <div className="min-w-0 flex-1"><ProgressBar label={t('update.fetching')} percent={done ? Math.floor((done / size) * 100) : null} /></div>
          <span className="shrink-0 text-caption tabular-nums text-text-secondary">{formatBytes(done)}/{formatBytes(size)}</span>
        </div>
      }>
        <IconButton icon={X} label={t('update.stop')} onClick={stop} />
      </Line>
    );
  }
  if (state === State.Installing) return <Line title={title} text={t(system === 'linux' ? 'update.installing_password' : 'update.installing')}><Spinner /></Line>;
  if (state === State.Ready) return <Line title={title} text={t('update.ready_text')}><Button variant="primary" icon={RotateCw} onClick={() => void install()}>{t('update.install')}</Button></Line>;
  return <Line title={title} text={t('update.there_text')}><Button variant="primary" icon={Download} onClick={() => void fetch()}>{t('update.fetch', { size: formatBytes(size) })}</Button></Line>;
}

function Line({ title, text, below, children }: { title: string; text?: string; below?: React.ReactNode; children?: React.ReactNode }) {
  return (
    <div className="flex items-center gap-4">
      <div className="min-w-0 flex-1">
        <b className="block font-semibold">{title}</b>
        {text && <p className="text-[13px] text-text-secondary">{text}</p>}
        {below}
      </div>
      {children}
    </div>
  );
}
