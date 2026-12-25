import { ArrowRight } from 'lucide-react';
import { Fragment, useState } from 'react';
import { BotsService } from '../../api/localai/internal/api';
import { Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { PageHeader, PANEL } from '../../layout/page-panel';
import { unwrap } from '../../lib/call';
import { useLeave } from '../../lib/leave-guard';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { AbilitiesCard } from './abilities-card';
import { AdvancedPart } from './advanced-part';
import { BotAvatar } from './bot-avatar';
import { changedParts, whyNotSaved } from './character';
import { IdentityCard } from './identity-card';
import { SoulCard } from './soul-card';
import { TrialPanel } from './trial-panel';
import { useUnsavedGuard } from './use-unsaved-guard';

/** Changes an assistant, or finishes a new one when `start` has no id. Beside it the person can try what is being written. */
export function BotEditor({ start, onClose }: { start: Bot; onClose: () => void }) {
  const [draft, setDraft] = useState(start);
  // What was there before a template replaced it. Gone with the next change, so that undo never takes away later work.
  const [before, setBefore] = useState<Bot | null>(null);
  const confirm = useConfirm();
  const leave = useLeave();
  const { busy, run } = useAction();
  const isNew = !start.id;
  const parts = changedParts(start, draft);
  const dirty = isNew || parts.length > 0;
  const problem = whyNotSaved(draft);
  const name = draft.name.trim() || t('bots.new_name');
  const thing = {
    icon: <BotAvatar face={draft.avatar} size="md" />,
    title: name,
    detail: isNew ? t('bots.never_saved') : t('bots.changed', { parts: parts.map((part) => t(`bots.${part}`).toLowerCase()).join(', ') }),
  };

  const edit = (change: Partial<Bot>) => {
    setBefore(null);
    setDraft((now) => new Bot({ ...now, ...change })); // choosing a folder takes a while, and what is written meanwhile must stay
  };
  const replace = (change: Partial<Bot>) => {
    setBefore(draft);
    setDraft(new Bot({ ...draft, ...change }));
  };
  const undo = () => {
    if (before) setDraft(before);
    setBefore(null);
  };

  const save = () => run(async () => void (await unwrap(BotsService.SaveBot(draft), new Bot())), t('bots.saved', { name }));
  useUnsavedGuard({ dirty, thing, problem, save });
  const drop = async () => {
    if (!(await confirm({ title: t('leave.drop_title'), text: t('leave.drop_text'), thing, confirmLabel: t('leave.drop_ok'), cancelLabel: t('leave.stay'), danger: true }))) return;
    if (isNew) return onClose();
    setBefore(null);
    setDraft(start);
  };

  return (
    <main className={`${PANEL} relative flex-1`}>
      <PageHeader focusTitle title={name} subtitle={t(isNew ? 'bots.never_saved' : dirty ? 'bots.unsaved' : 'bots.editing')} onBack={() => leave(onClose)} />
      <div className="flex min-h-0 flex-1">
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="min-h-0 flex-1 overflow-y-auto p-4">
            <div className="mx-auto flex max-w-[760px] flex-col gap-4">
              <Strip />
              <IdentityCard bot={draft} onEdit={edit} />
              <SoulCard bot={draft} onEdit={edit} onReplace={replace} onUndo={before ? undo : undefined} />
              <AbilitiesCard bot={draft} onEdit={edit} />
              <AdvancedPart bot={draft} />
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-2 border-t border-border px-4 py-2.5">
            <span className={`min-w-0 flex-1 text-[13px] ${dirty ? 'text-warning-text' : 'text-text-muted'}`}>{t(dirty ? 'bots.bar_unsaved' : 'bots.bar_same')}{dirty && problem && `. ${problem}`}</span>
            <Button size="sm" disabled={!dirty || busy} onClick={() => void drop()}>{t('bots.drop')}</Button>
            <Button size="sm" variant="primary" loading={busy} disabled={!dirty || !!problem} onClick={async () => { if (await save()) onClose(); }}>{t('bots.save')}</Button>
          </div>
        </div>
        <TrialPanel bot={draft} />
      </div>
    </main>
  );
}

const ORDER = ['bots.identity', 'bots.soul', 'bots.abilities', 'bots.rules'] as const;

/** In which order the model reads the parts, and that the rules of the app have the last word. */
function Strip() {
  return (
    <p className="flex flex-wrap items-center gap-1.5 text-caption text-text-secondary">
      {ORDER.map((part, i) => (
        <Fragment key={part}>
          {i > 0 && <ArrowRight className="size-3 shrink-0 text-text-muted" aria-hidden />}
          <span className={`rounded-md bg-surface-tertiary px-2 py-1 ${i === ORDER.length - 1 ? 'text-text-muted' : ''}`}>{t(part)}</span>
        </Fragment>
      ))}
    </p>
  );
}
