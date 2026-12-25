import { useState } from 'react';
import { Button } from '../../components/button';
import { Loading, LoadFailed } from '../../components/call-state';
import { useConfirm } from '../../components/confirm-dialog';
import { PageHeader, PANEL } from '../../layout/page-panel';
import { lettersOver } from '../../lib/count-letters';
import { useGuard, useLeave } from '../../lib/leave-guard';
import { t } from '../../lib/translate';
import { useBots, useBotsStore } from './bots-context';
import { BOTS_LIST, newBot, type BotsView } from './bots-view';
import { MOST } from './character';
import { SoulBox } from './soul-box';
import { TemplateChoice } from './template-choice';

/** The first step of a new assistant: a kind on the left, its whole text on the right. Nothing is stored yet. */
export function CreateBot({ first, onShow }: { first: string; onShow: (view: BotsView) => void }) {
  const store = useBotsStore();
  const templates = useBots((state) => state.templates);
  const confirm = useConfirm();
  const leave = useLeave();
  const [picked, setPicked] = useState<string | null>(first || null);
  const [written, setWritten] = useState<Record<string, string>>({}); // changed texts, so that looking at another kind loses nothing
  const all = templates.status === 'ready' ? templates.data : [];
  const kind = picked ?? all[0]?.id ?? '';
  const template = all.find(({ id }) => id === kind);
  const soul = written[kind] ?? template?.soul ?? '';
  const changed = Object.entries(written).some(([id, text]) => text !== (all.find((one) => one.id === id)?.soul ?? ''));
  useGuard(changed, async () => (await confirm({ title: t('leave.drop_title'), text: t('leave.drop_text'), confirmLabel: t('leave.drop_ok'), cancelLabel: t('leave.stay'), danger: true })) !== null);
  const back = () => leave(() => onShow(BOTS_LIST));

  return (
    <main className={`${PANEL} relative flex-1`}>
      <PageHeader focusTitle title={t('bots.create')} subtitle={t('bots.create_text')} onBack={back} />
      <div className="flex min-h-0 flex-1">
        <div className="w-[272px] shrink-0 overflow-y-auto border-r border-border p-3 max-[1180px]:w-[240px]">
          {templates.status === 'loading' && <Loading />}
          {templates.status === 'failed' && <LoadFailed message={templates.message} onRetry={() => void store.load()} />}
          {templates.status === 'ready' && <TemplateChoice blank templates={all} value={kind} onChange={setPicked} />}
        </div>
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="min-h-0 flex-1 overflow-y-auto p-5">
            <div className="mx-auto flex max-w-[720px] flex-col gap-3">
              <h2 className="text-[18px] font-semibold [overflow-wrap:anywhere]">{template?.name ?? t('bots.blank')}</h2>
              <SoulBox key={kind} rows={15} value={soul} onChange={(text) => setWritten({ ...written, [kind]: text })} />
            </div>
          </div>
          <div className="flex shrink-0 items-center justify-end gap-2 border-t border-border px-4 py-2.5">
            <Button onClick={back}>{t('common.cancel')}</Button>
            <Button variant="primary" disabled={templates.status !== 'ready' || lettersOver(soul, MOST.soul) > 0} onClick={() => onShow(newBot(template, soul))}>{t('bots.create_ok')}</Button>
          </div>
        </div>
      </div>
    </main>
  );
}
