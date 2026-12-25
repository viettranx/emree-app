import { Box } from 'lucide-react';
import { use, type ReactNode } from 'react';
import { OpenModels } from '../lib/open-models';
import { t, type TextKey } from '../lib/translate';
import { Button } from './button';

/** What stops every kind of work with a model, and whether trying again can help. */
const KNOWN: Record<string, { title: TextKey; text: TextKey; again: boolean }> = {
  no_engine: { title: 'failure.no_engine_title', text: 'failure.no_engine_text', again: false },
  no_model: { title: 'failure.no_model_title', text: 'failure.no_model_text', again: true },
  no_look: { title: 'failure.no_look_title', text: 'failure.no_look_text', again: true },
  no_memory: { title: 'failure.no_memory_title', text: 'failure.no_memory_text', again: true },
};

type Other = { title: string; text: string; again?: boolean };

/** The words for a reason. `again` is the name of the button that tries again, `other` is for every reason not known here. */
export function tellFailure(code: string, again: string, other: Other) {
  const known = KNOWN[code];
  return known ? { title: t(known.title), text: t(known.text, { again }), again: known.again } : { again: true, ...other };
}

type Props = {
  code: string;
  /** The name of the button that tries again. */
  again: string;
  /** For every other reason. */
  other: Other;
  /** That button, when it belongs in the card. */
  children?: ReactNode;
};

/** Says why a piece of work could not be finished and what to do about it. */
export function FailureCard({ code, again, other, children }: Props) {
  const openModels = use(OpenModels);
  const told = tellFailure(code, again, other);
  return (
    <div className="flex gap-2.5 rounded-xl border border-error/20 bg-surface-secondary/70 px-3.5 py-3 shadow-sm">
      <i className="mt-2 size-1.5 shrink-0 rounded-full bg-error" aria-hidden />
      <div className="min-w-0 flex-1">
        <p className="font-semibold">{told.title}</p>
        <p className="mt-0.5 text-[13px] text-text-secondary">{told.text}</p>
        <div className="mt-2.5 flex flex-wrap gap-2 empty:hidden">
          {(code === 'no_model' || code === 'no_look') && <Button size="sm" variant="primary" icon={Box} onClick={openModels}>{t('failure.open_models')}</Button>}
          {told.again && children}
        </div>
      </div>
    </div>
  );
}
