import { useState } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { TextField } from '../../components/text-field';
import { t } from '../../lib/translate';
import { BotAvatar } from './bot-avatar';
import { MOST } from './character';
import { EditorCard } from './editor-card';
import { FaceDialog } from './face-dialog';
import { SuggestField } from './suggest-field';

const SELF = t('bots.calls_self_ideas').split(', ');
const YOU = t('bots.calls_you_ideas').split(', ');

export function IdentityCard({ bot, onEdit }: { bot: Bot; onEdit: (change: Partial<Bot>) => void }) {
  const [choosing, setChoosing] = useState(false);
  return (
    <EditorCard n={1} title={t('bots.identity')} text={t('bots.identity_text')}>
      <div className="flex gap-4">
        <div className="flex shrink-0 flex-col items-center gap-2 pt-1">
          <BotAvatar face={bot.avatar} size="lg" />
          <Button variant="ghost" size="sm" onClick={() => setChoosing(true)}>{t('bots.face')}</Button>
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-3">
          <TextField label={t('bots.name')} value={bot.name} most={MOST.name} error={bot.name.trim() ? undefined : t('bots.no_name')} onChange={(name) => onEdit({ name })} />
          <TextField label={t('bots.about')} placeholder={t('bots.about_example')} value={bot.about} most={MOST.about} counted onChange={(about) => onEdit({ about })} />
          <div className="grid grid-cols-2 gap-3.5">
            <SuggestField label={t('bots.calls_self')} value={bot.calls_self} most={MOST.calls_self} suggestions={SELF} onChange={(calls_self) => onEdit({ calls_self })} />
            <SuggestField label={t('bots.calls_you')} value={bot.calls_you} most={MOST.calls_you} suggestions={YOU} onChange={(calls_you) => onEdit({ calls_you })} />
          </div>
        </div>
      </div>
      {choosing && <FaceDialog face={bot.avatar} onChoose={(avatar) => onEdit({ avatar })} onClose={() => setChoosing(false)} />}
    </EditorCard>
  );
}
