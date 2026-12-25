import { AudioLines, Check, Info, Languages, Lightbulb, MessageSquare, ScanText } from 'lucide-react';
import { useState } from 'react';
import type { Model } from '../../api/localai/internal/models';
import { Note } from '../../components/note';
import { t } from '../../lib/translate';
import { chatThatTranslates, familiesFor } from './families';
import { FamilyCard } from './family-card';
import type { Role } from './model-actions';

const ICONS = { chat: MessageSquare, translate: Languages, speech: AudioLines, ocr: ScanText };

/** The models for one kind of work, with the suggestion for this machine on top. */
export function RoleGroup({ models, role }: { models: Model[]; role: Role }) {
  const { suggested, others: sorted } = familiesFor(models, role);
  // The order is the one from when the page was opened: a card must not jump away when its download ends.
  const [order] = useState(() => sorted.map(([level]) => level?.family));
  const place = ([level]: Model[]) => (order.indexOf(level?.family) + 1 || order.length + 1);
  const others = sorted.toSorted((a, b) => place(a) - place(b));
  if (!suggested && others.length === 0) return null;
  const Icon = ICONS[role];
  const standIn = models.find((model) => model.used_for.includes(role) && !model.roles.includes(role));
  const enough = role === 'translate' ? chatThatTranslates(models) : undefined;
  const best = suggested?.find((model) => model.best_for.includes(role));
  return (
    <section aria-label={t(`models.${role}`)} className="flex flex-col gap-3">
      <h2 className="flex items-center gap-2 text-[15px] font-semibold">
        <Icon className="size-4 text-cat-doc" aria-hidden />
        {t(`models.${role}`)}
      </h2>
      {standIn && (
        <Note tone="muted" icon={Lightbulb} title={t('models.chat_translates', { name: standIn.name })}>
          {best ? t('models.chat_translates_text', { best: best.name }) : t('models.chat_translates_only')}
        </Note>
      )}
      {enough ? <Note tone="muted" icon={Check} title={t('models.chat_translates', { name: enough.name })}>{t('models.chat_translates_well')}</Note> : suggested ? <FamilyCard levels={suggested} role={role} suggested /> : <Note tone="muted" icon={Info} title={t('models.none_fits_title')}>{t('models.none_fits_text')}</Note>}
      {others.length > 0 && (
        <>
          {!enough && <h3 className="text-caption font-medium text-text-muted">{t('models.others')}</h3>}
          <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,340px),1fr))] gap-3">
            {others.map((levels) => <FamilyCard key={levels[0]?.family} levels={levels} role={role} />)}
          </div>
        </>
      )}
    </section>
  );
}
