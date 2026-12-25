import { LayoutTemplate, RotateCcw, Undo2 } from 'lucide-react';
import { useState } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { t } from '../../lib/translate';
import { useBots } from './bots-context';
import { BUILT_IN } from './bots-store';
import { fromTemplate } from './character';
import { EditorCard } from './editor-card';
import { SoulBox } from './soul-box';
import { TemplateDialog } from './template-dialog';
import { TemplateIcon } from './template-icon';

type Props = {
  bot: Bot;
  onEdit: (change: Partial<Bot>) => void;
  /** A change that takes a written text away, so it can be undone. */
  onReplace: (change: Partial<Bot>) => void;
  onUndo?: () => void;
};

export function SoulCard({ bot, onEdit, onReplace, onUndo }: Props) {
  const templates = useBots((state) => (state.templates.status === 'ready' ? state.templates.data : null));
  const confirm = useConfirm();
  const [choosing, setChoosing] = useState(false);
  const template = templates?.find(({ id }) => id === bot.template);

  const reset = async () => {
    if (!template) return;
    const answer = await confirm({
      title: t('bots.reset_title', { name: template.name }),
      text: t('bots.reset_text'),
      also: { label: t('bots.reset_also'), checked: false },
      confirmLabel: t('bots.reset_ok'),
      danger: true,
    });
    if (answer) onReplace(answer.also ? { ...fromTemplate(template), model: '' } : { soul: template.soul });
  };

  return (
    <EditorCard n={2} title={t('bots.soul_title')} text={t('bots.soul_text')}>
      <div className="mb-3 flex min-h-8 flex-wrap items-center gap-2 text-[13px] text-text-secondary">
        <span className="flex min-w-0 flex-1 items-center gap-2">
          <TemplateIcon id={template?.id ?? ''} className="size-3.5 text-accent" />
          <span className="min-w-0 [overflow-wrap:anywhere]">
            {template ? <>{t('bots.based_on')} <b className="font-semibold text-text-primary">{template.name}</b></> : t(bot.id === BUILT_IN ? 'bots.built_in' : 'bots.blank_text')}
          </span>
        </span>
        {onUndo && <Button variant="ghost" size="sm" icon={Undo2} onClick={onUndo}>{t('bots.undo')}</Button>}
        <Button size="sm" icon={LayoutTemplate} disabled={!templates} onClick={() => setChoosing(true)}>{t('bots.other_template')}</Button>
        {template && <Button variant="ghost" size="sm" icon={RotateCcw} onClick={() => void reset()}>{t('bots.reset')}</Button>}
      </div>
      <SoulBox rows={13} value={bot.soul} onChange={(soul) => onEdit({ soul })} />
      {choosing && templates && <TemplateDialog templates={templates} now={bot.template} onChoose={({ id, soul }) => onReplace({ template: id, soul })} onClose={() => setChoosing(false)} />}
    </EditorCard>
  );
}
