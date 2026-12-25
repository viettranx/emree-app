import { useEffect } from 'react';
import { AppInfo, SystemService } from './api/localai/internal/api';
import { Button } from './components/button';
import { ConfirmProvider } from './components/confirm-dialog';
import { QuitButton } from './components/quit-button';
import { Spinner } from './components/spinner';
import { ToastProvider } from './components/toast';
import { TooltipLayer } from './components/tooltip-layer';
import { AppShell } from './layout/app-shell';
import { ApplyTheme, asTheme } from './lib/apply-theme';
import { dataState, unwrap } from './lib/call';
import { SettingsProvider, useSettings } from './lib/settings-context';
import { t } from './lib/translate';
import { useCall } from './lib/use-call';
import { DeleteDataProvider } from './screens/delete-data/delete-data-provider';
import { DeletedPage } from './screens/delete-data/delete-pages';
import { ModelsProvider } from './screens/models/models-context';
import { ProblemScreen } from './screens/problem/problem-screen';
import { Onboarding } from './screens/welcome/onboarding';

const loadInfo = () => unwrap(SystemService.GetAppInfo(), new AppInfo());

export function App() {
  return (
    <ToastProvider>
      <ConfirmProvider>
        <div className="relative flex size-full flex-col overflow-hidden bg-surface-primary text-text-primary">
          <DeleteDataProvider>
            <Content />
          </DeleteDataProvider>
        </div>
        <TooltipLayer />
      </ConfirmProvider>
    </ToastProvider>
  );
}

function Content() {
  const { state, reload } = useCall(loadInfo);
  useEffect(() => {
    const check = () => void reload();
    dataState.addEventListener('check', check);
    return () => dataState.removeEventListener('check', check);
  }, [reload]);

  // Without open data there are no settings to read, so these pages follow the machine's theme.
  switch (state.status) {
    case 'loading':
      return <Starting />;
    case 'failed':
      return (
        <>
          <ApplyTheme theme="system" />
          <ProblemScreen title={t('problem.info_title')} message={state.message} action={<Button variant="primary" onClick={reload}>{t('common.retry')}</Button>} />
        </>
      );
    case 'ready': {
      const info = state.data;
      return (
        <>
          <title>{info.name}</title>
          {info.problem ? (
            <>
              <ApplyTheme theme="system" />
              <ClosedData problem={info.problem} />
            </>
          ) : (
            <SettingsProvider>
              <ModelsProvider>
                <Entry info={info} />
              </ModelsProvider>
            </SettingsProvider>
          )}
        </>
      );
    }
  }
}

function Starting() {
  return (
    <>
      <ApplyTheme theme="system" />
      <p role="status" className="canvas-dots window-drag flex flex-1 items-center justify-center gap-2 text-[13px] text-text-secondary">
        <Spinner />
        {t('app.starting')}
      </p>
    </>
  );
}

/** The first steps come before everything else. When the settings cannot be read nobody is sent through them again. */
function Entry({ info }: { info: AppInfo }) {
  const { state } = useSettings();
  if (state.status === 'loading') return <Starting />;
  if (state.status === 'failed' || state.data['app.welcomed'] === true) return <AppShell info={info} />;
  return (
    <>
      <ApplyTheme theme={asTheme(state.data['ui.theme'])} />
      <Onboarding os={info.os} />
    </>
  );
}

function ClosedData({ problem: { code, message_vi } }: { problem: NonNullable<AppInfo['problem']> }) {
  // Not a problem: the person deleted it.
  if (code === 'data_deleted') return <DeletedPage />;
  // Opening the app again does not help with newer data.
  const hint = code === 'data_newer' ? undefined : t('problem.reopen');
  return <ProblemScreen title={t('problem.title')} code={code} message={message_vi} hint={hint} action={<QuitButton />} />;
}
