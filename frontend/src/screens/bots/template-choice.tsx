import type { RefObject } from 'react';
import type { Template } from '../../api/localai/internal/bots';
import { RadioGroup } from '../../components/radio-group';
import { t } from '../../lib/translate';
import { TemplateIcon } from './template-icon';

type Props = { templates: Template[]; /** Also offers to begin with nothing, as the id ''. */ blank?: boolean; value: string; onChange: (id: string) => void; first?: RefObject<HTMLButtonElement | null> };

export function TemplateChoice({ templates, blank = false, value, onChange, first }: Props) {
  const kinds = templates.map(({ id, name, purpose }) => ({ id, name, purpose }));
  if (blank) kinds.push({ id: '', name: t('bots.blank'), purpose: t('bots.blank_text') });
  return (
    <RadioGroup
      label={t('bots.kinds')}
      first={first}
      value={value}
      onChange={onChange}
      className="flex flex-col gap-1"
      optionClass="flex items-center gap-3 rounded-xl p-2.5 text-left text-text-primary transition-colors hover:bg-surface-tertiary aria-checked:bg-accent/12"
      options={kinds.map(({ id, name, purpose }) => ({
        value: id,
        content: (
          <>
            <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-surface-tertiary text-text-secondary transition-colors group-aria-checked:bg-accent-fill group-aria-checked:text-on-accent">
              <TemplateIcon id={id} className="size-4" />
            </span>
            <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
              <b className="block text-[13.5px] font-semibold">{name}</b>
              <span className="block text-caption text-text-secondary">{purpose}</span>
            </span>
          </>
        ),
      }))}
    />
  );
}
