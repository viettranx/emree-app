import { RotateCcw, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { BotsService } from '../../api/localai/internal/api';
import { Template } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { TextField } from '../../components/text-field';
import { PageHeader, PANEL } from '../../layout/page-panel';
import { unwrap } from '../../lib/call';
import { useLeave } from '../../lib/leave-guard';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { BUILT_IN_FACE } from './faces';
import { MOST, whyNotSaved } from './character';
import { SoulBox } from './soul-box';
import { TemplateIcon } from './template-icon';
import { useUnsavedGuard } from './use-unsaved-guard';

/** Changes a template, or writes a new one when `start` has no id. */
export function TemplateEditor({ start, onClose }: { start: Template; onClose: () => void }) {
  const [draft, setDraft] = useState(start);
  const confirm = useConfirm();
  const leave = useLeave();
  const { busy, run } = useAction();
  const { id, shipped, edited } = start;
  const { name, purpose, soul } = draft;
  const edit = (change: Partial<Template>) => setDraft(new Template({ ...draft, ...change }));
  const dirty = name !== start.name || purpose !== start.purpose || soul !== start.soul;
  // What it is for goes by the same limit as the words about an assistant.
  const problem = whyNotSaved({ name, about: purpose, soul });
  const thing = { icon: <TemplateIcon id={id} className="size-5 text-accent" />, title: start.name || t('templates.new_title'), detail: start.purpose };

  const save = () => run(async () => void (await unwrap(BotsService.SaveTemplate(new Template({ ...draft, avatar: draft.avatar || BUILT_IN_FACE })), new Template())), t('templates.saved'));
  useUnsavedGuard({ dirty, thing, problem, save });
  const back = () => leave(onClose);

  const drop = async () => {
    const yes = await confirm({
      title: t(shipped ? 'templates.restore_title' : 'templates.delete_title'),
      text: t(shipped ? 'templates.restore_text' : 'templates.delete_text'),
      thing,
      confirmLabel: t(shipped ? 'templates.restore_ok' : 'templates.delete'),
      danger: true,
    });
    if (yes && (await run(async () => void (await unwrap(BotsService.DropTemplate(id), false)), t(shipped ? 'templates.restored' : 'templates.deleted')))) onClose();
  };

  const kind = !id ? undefined : t(edited ? 'templates.kind_edited' : shipped ? 'templates.kind_shipped' : 'templates.kind_own');
  return (
    <main className={`${PANEL} relative flex-1`}>
      <PageHeader
        focusTitle
        title={id ? t('templates.edit_title', { name: start.name }) : t('templates.new_title')}
        subtitle={kind}
        onBack={back}
        actions={
          <>
            {edited && <Button variant="ghost" size="sm" icon={RotateCcw} disabled={busy} onClick={() => void drop()}>{t('templates.restore')}</Button>}
            {id && !shipped && <Button variant="ghost" size="sm" icon={Trash2} disabled={busy} onClick={() => void drop()}>{t('templates.delete')}</Button>}
          </>
        }
      />
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <div className="mx-auto flex max-w-[720px] flex-col gap-4">
          <div className="grid grid-cols-2 gap-3.5">
            <TextField label={t('templates.name')} placeholder={t('templates.name_example')} value={name} most={MOST.name} onChange={(value) => edit({ name: value })} />
            <TextField label={t('templates.purpose')} placeholder={t('templates.purpose_example')} value={purpose} most={MOST.about} onChange={(value) => edit({ purpose: value })} />
          </div>
          <div>
            <p className="mb-1.5 text-[13px] font-medium text-text-secondary">{t('templates.soul')}</p>
            <SoulBox rows={15} value={soul} onChange={(value) => edit({ soul: value })} />
          </div>
        </div>
      </div>
      <div className="flex shrink-0 items-center justify-end gap-2 border-t border-border px-4 py-2.5">
        {dirty && problem && <span className="min-w-0 flex-1 text-[13px] text-warning-text">{problem}</span>}
        <Button onClick={back}>{t('common.cancel')}</Button>
        <Button variant="primary" loading={busy} disabled={!dirty || !!problem} onClick={async () => { if (await save()) onClose(); }}>{t('templates.save')}</Button>
      </div>
    </main>
  );
}
