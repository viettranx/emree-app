import { useCallback, useRef } from 'react';
import { BotsService } from '../../api/localai/internal/api';
import type { Bot, Part } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { Loading, LoadFailed } from '../../components/call-state';
import { Dialog } from '../../components/dialog';
import { Pill } from '../../components/pill';
import { unwrap } from '../../lib/call';
import { t, type TextKey } from '../../lib/translate';
import { useCall } from '../../lib/use-call';

const TITLES: Record<string, { title: TextKey; byApp: boolean }> = {
  rules: { title: 'bots.rules', byApp: true },
  identity: { title: 'bots.identity', byApp: false },
  soul: { title: 'bots.soul_title', byApp: false },
  abilities: { title: 'bots.abilities', byApp: true },
};

/** Everything the model is told, only to be read. */
export function PromptDialog({ bot, onClose }: { bot: Bot; onClose: () => void }) {
  const load = useCallback(() => unwrap<Part[]>(BotsService.PreviewPrompt(bot), []), [bot]); // useCall loads again for another function
  const { state, reload } = useCall(load);
  const first = useRef<HTMLButtonElement>(null);
  return (
    <Dialog wide title={t('prompt.title')} text={t('prompt.text')} first={first} onClose={onClose} footer={<Button ref={first} onClick={onClose}>{t('common.close')}</Button>}>
      {state.status === 'loading' && <Loading />}
      {state.status === 'failed' && <LoadFailed message={state.message} onRetry={() => void reload()} />}
      {state.status === 'ready' && state.data.map(({ kind, text }) => {
        const part = TITLES[kind];
        return (
          <section key={kind}>
            <h3 className="mb-1.5 flex min-h-6 items-center gap-2 text-[13px] font-semibold text-text-primary">
              {part && t(part.title)}
              {part?.byApp && <Pill>{t('prompt.by_app')}</Pill>}
            </h3>
            <p className="whitespace-pre-wrap rounded-lg border border-border bg-surface-primary px-3 py-2 text-[13px] leading-[1.6] [overflow-wrap:anywhere]">{text}</p>
          </section>
        );
      })}
    </Dialog>
  );
}
