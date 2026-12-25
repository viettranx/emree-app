import { Pencil, Plus } from 'lucide-react';
import { Template } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { StateIcon } from '../../components/state-icon';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useBots } from './bots-context';
import type { BotsView } from './bots-view';
import { TemplateIcon } from './template-icon';

const LONGEST = 140;

/** Enough of the text to know it again. */
function beginning(soul: string): string {
  const line = soul.trimStart().split('\n')[0] ?? '';
  return line.length > LONGEST ? `${line.slice(0, line.lastIndexOf(' ', LONGEST) + 1 || LONGEST).trimEnd()}…` : line;
}

export function TemplateLibrary({ onShow }: { onShow: (view: BotsView) => void }) {
  const templates = useBots((state) => state.templates);
  if (templates.status !== 'ready') return null;
  return (
    <>
      <p className="text-[13px] text-text-secondary">{t('templates.text')}</p>
      <ul className="grid grid-cols-2 gap-3.5">
        {templates.data.map((template) => (
          <li key={template.id} aria-label={template.name} className="flex min-w-0 flex-col rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 shadow-[var(--shadow-1)] dark:bg-surface-secondary">
            <div className="flex items-start gap-3">
              <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent/12 text-accent"><TemplateIcon id={template.id} className="size-5" /></span>
              <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                <h2 className="text-[14.5px] font-semibold">{template.name}</h2>
                <p className="text-caption text-text-secondary">{template.purpose}</p>
              </div>
              {template.edited && <StateIcon icon={Pencil} tone="info" label={t('templates.edited')} />}
            </div>
            <p className="mt-3 text-[13px] leading-5 text-text-secondary [overflow-wrap:anywhere]">{beginning(template.soul)}</p>
            <div className="mt-auto flex justify-end gap-1.5 pt-3">
              <Button variant="ghost" size="sm" icon={Pencil} onClick={() => onShow({ name: 'template', start: template })}>{t('templates.edit')}</Button>
              <Button size="sm" onClick={() => onShow({ name: 'create', template: template.id })}>{t('bots.create')}</Button>
            </div>
          </li>
        ))}
        <li className="flex min-h-32">
          <button type="button" onClick={() => onShow({ name: 'template', start: new Template() })} className={`flex flex-1 cursor-pointer flex-col items-center justify-center gap-1.5 rounded-[var(--radius-panel)] border border-dashed border-text-muted/60 p-4 text-center transition-colors hover:border-accent hover:text-accent ${FOCUS}`}>
            <Plus className="size-5 text-accent" aria-hidden />
            <b className="font-semibold">{t('templates.new')}</b>
          </button>
        </li>
      </ul>
    </>
  );
}
