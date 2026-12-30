import { ArrowLeft, ArrowRight, Download, RotateCcw, TriangleAlert, Usb } from 'lucide-react';
import { useEffect, useState } from 'react';
import { State } from '../../api/localai/internal/driver';
import { Status } from '../../api/localai/internal/fit';
import { View } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { LoadFailed } from '../../components/call-state';
import { LanguageSwitch } from '../../components/language-switch';
import { Note } from '../../components/note';
import { Spinner } from '../../components/spinner';
import { useToast } from '../../components/toast';
import { PANEL } from '../../layout/page-panel';
import { LiveFooter } from '../../layout/privacy-footer';
import { messageOf } from '../../lib/call';
import { formatBytes } from '../../lib/format';
import { stepOfChange } from '../../lib/language';
import { useSettings } from '../../lib/settings-context';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { hasChatModel } from '../models/chat-ready';
import { ImportNote } from '../models/import-note';
import { useModels, useModelsStore } from '../models/models-context';
import { progressOf } from '../models/models-store';
import { MachineLooking, MachineStep } from './machine-step';
import { ChooseModel, YourModel } from './model-step';
import { startersOf, withFast } from './starters';
import { useDriver } from './use-driver';
import { useVC } from './use-vc';
import { WelcomeStep } from './welcome-step';

const STEPS = 3;

/** The first start. Nothing else of the app can be reached before there is a model to chat with. */
export function Onboarding({ os }: { os: string }) {
  const store = useModelsStore();
  const state = useModels((all) => all);
  const { save } = useSettings();
  const toast = useToast();
  const { busy, run } = useAction();
  const [went, setWent] = useState(stepOfChange);
  const [picked, setPicked] = useState<string | null>(null);
  const [showAll, setShowAll] = useState(false);
  const [checking, setChecking] = useState(false);
  const [fastOn, setFastOn] = useState(false);
  useEffect(() => void store.load(), [store]);

  const { view, importing } = state;
  const data = view.status === 'ready' ? view.data : new View();
  const ready = hasChatModel(data);
  const chats = data.models.filter((model) => model.roles.includes('chat'));
  const owned = chats.find((model) => model.installed && model.used_for.includes('chat')) ?? chats.find((model) => model.installed);
  const getting = chats
    .filter((model) => !model.installed)
    .map((model) => ({ model, progress: progressOf(state, model) }))
    .find(({ progress }) => progress);
  // Someone who closed the app during the download comes back to it, and stays there whatever becomes of it.
  if (went === null && (ready || getting)) setWent(STEPS);
  const step = went ?? 1;
  const mine = ready && owned ? { model: owned, progress: null } : getting;
  const usual = startersOf(data.models);
  const fast = chats.find((model) => model.own_engine && !model.starter && !model.listed && model.offered && !model.installed && !model.broken && model.fit.status !== Status.Locked);
  const starters = fast && fastOn ? withFast(usual, fast) : usual;
  const failed = chats.find((model) => model.broken);
  const { driver: trouble } = data.machine;
  const driver = useDriver(!!trouble);
  const vc = useVC(() => void check());
  const restart = !!trouble && driver.state === State.Restart;
  const stuck = view.status !== 'ready' || checking || !data.engine_ready || vc.missing || (!!trouble && driver.state === State.Installing);
  async function check() {
    setChecking(true);
    await Promise.all([store.load(), driver.look(), vc.look()]);
    setChecking(false);
  }
  const chosen = starters.all.find(({ id }) => id === picked) ?? starters.best;
  const roomy = !chosen || data.machine.disk_free <= 0 || chosen.size < data.machine.disk_free;
  const choosing = step === STEPS && view.status === 'ready' && !mine;

  const get = (id: string) => run(() => store.download(id).then(store.load));
  const enter = () => save('app.welcomed', true).catch((error: unknown) => toast(messageOf(error), 'err'));

  return (
    <>
      <div className="flex min-h-0 flex-1 p-2.5 pb-1.5">
        <main className={`${PANEL} canvas-dots flex-1`}>
          <div className="window-drag relative flex h-12 shrink-0 items-center justify-center">
            <div className="flex gap-1.5" role="img" aria-label={t('welcome.step', { n: String(step), all: String(STEPS) })}>
              {Array.from({ length: STEPS }, (_, i) => <i key={i} className={`h-1.5 w-11 rounded-full ${i < step ? 'bg-accent' : 'bg-text-muted/25'}`} />)}
            </div>
            <div className="absolute inset-y-0 right-3 flex items-center"><LanguageSwitch small step={step} /></div>
          </div>
          <div className="relative flex min-h-0 flex-1 flex-col overflow-y-auto px-6 pb-6">
            <div className="m-auto flex w-full max-w-[760px] flex-col gap-5" key={step}>
              {step === 1 && <WelcomeStep os={os} />}
              {step === 2 && view.status === 'loading' && <MachineLooking />}
              {step === STEPS && view.status === 'loading' && (
                <p role="status" className="flex items-center justify-center gap-2 text-text-secondary"><Spinner />{t('welcome.looking')}</p>
              )}
              {step > 1 && view.status === 'failed' && <LoadFailed message={view.message} onRetry={() => void store.load()} />}
              {step === 2 && view.status === 'ready' && (
                <MachineStep view={data} starters={usual} driver={driver} vc={vc} checking={checking} onCheck={() => void check()} fast={fast} fastOn={fastOn} onFast={(on) => { setFastOn(on); setPicked(null); }} />
              )}
              {step === STEPS && view.status === 'ready' && (
                <>
                  {mine ? <YourModel {...mine} engineReady={data.engine_ready} /> : (
                    <ChooseModel starters={starters} chosen={chosen} onChoose={setPicked} showAll={showAll} onShowAll={() => setShowAll(true)} roomy={roomy} diskFree={data.machine.disk_free} />
                  )}
                  {failed && <Note tone="warn" icon={TriangleAlert} title={t('fast.failed')}>{t('fast.failed_text')}</Note>}
                  <ImportNote />
                </>
              )}
            </div>
          </div>
          <div className="flex min-h-[60px] shrink-0 items-center gap-2.5 border-t border-border bg-surface-secondary px-4 py-3">
            {step > 1 && <Button icon={ArrowLeft} onClick={() => setWent(step - 1)}>{t('welcome.back')}</Button>}
            <span className="flex-1" />
            {choosing && <Button icon={Usb} disabled={importing} onClick={() => void store.importFolder()}>{t('models.import')}</Button>}
            {step === 1 && <Button variant="primary" icon={ArrowRight} onClick={() => setWent(2)}>{t('welcome.start')}</Button>}
            {step === 2 && (
              <Button variant={trouble && !stuck ? 'secondary' : 'primary'} icon={ArrowRight} disabled={stuck} onClick={() => setWent(STEPS)}>{t(trouble && !stuck ? 'welcome.later' : 'welcome.next')}</Button>
            )}
            {step === 2 && restart && <Button variant="primary" icon={RotateCcw} onClick={() => void driver.restart()}>{t('parts.restart')}</Button>}
            {choosing && chosen && (
              <Button variant="primary" icon={Download} loading={busy} disabled={!roomy || importing} onClick={() => void get(chosen.id)}>{t('models.get_size', { size: formatBytes(chosen.size) })}</Button>
            )}
            {step === STEPS && !choosing && <Button variant="primary" icon={ArrowRight} disabled={!ready} onClick={() => void enter()}>{t('welcome.enter')}</Button>}
          </div>
        </main>
      </div>
      <LiveFooter />
    </>
  );
}
