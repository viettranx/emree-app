import { ExternalLink } from 'lucide-react';
import { createContext, use, type ReactNode } from 'react';
import type { Source } from '../../api/localai/internal/agent';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { Doubted } from './doubted';
import { plain } from './step-text';

/** The pages an answer refers to as [1]. Without `open` they can only be read, as while the answer is still being written. */
type Cited = { sources: Source[]; open?: (source: Source) => void };

export const Citations = createContext<Cited>({ sources: [] });

const tipOf = ({ title, host }: Source) => [plain(title), t('web.open', { host: plain(host) })].filter(Boolean).join('. ');
const nameOf = ({ n, title, host }: Source) => t('web.source_n', { n: String(n), name: plain(title || host), host: plain(host) });

/** Words with a small number for each [n] that is a page of this answer. Any other stays as it was written. */
export const withCitations = (text: string): ReactNode =>
  text.split(/([ \t]?\[\d{1,2}\])/).map((part, i) => (i % 2 ? <Cite key={i} raw={part} /> : <Doubted key={i} text={part} />));

function Cite({ raw }: { raw: string }) {
  const { sources, open } = use(Citations);
  const n = Number(raw.replace(/\D/g, ''));
  const source = sources.find((one) => one.n === n);
  if (!source) return raw;
  const look = 'ml-0.5 align-super text-[12px] font-semibold leading-none text-accent';
  if (!open) return <span className={look}>{n}</span>;
  return (
    <button type="button" onClick={() => open(source)} aria-label={nameOf(source)} data-tip={tipOf(source)} className={cn(look, 'cursor-pointer rounded px-0.5 hover:underline', FOCUS)}>{n}</button>
  );
}

const CHIP = 'inline-flex h-7 max-w-full items-center gap-1.5 rounded-full border border-border bg-surface-primary px-2.5 text-[12.5px] font-medium text-text-secondary';

/** Below an answer: every page that was read for it. */
export function SourceList() {
  const { sources, open } = use(Citations);
  if (sources.length === 0) return null;
  return (
    <div role="group" aria-label={t('web.sources')} className="flex min-w-0 flex-wrap items-center gap-1.5">
      <span className="text-[12.5px] font-medium text-text-secondary">{t('web.sources')}:</span>
      {sources.map((source) => {
        const face = <><b className="text-accent">{source.n}</b><span className="min-w-0 truncate">{plain(source.host)}</span></>;
        if (!open) return <span key={source.n} data-tip={plain(source.title)} className={CHIP}>{face}</span>;
        return (
          <button key={source.n} type="button" onClick={() => open(source)} aria-label={nameOf(source)} data-tip={tipOf(source)} className={cn(CHIP, 'cursor-pointer transition-colors hover:border-accent/40 hover:text-text-primary', FOCUS)}>
            {face}
            <ExternalLink className="size-3 shrink-0 text-text-muted" aria-hidden />
          </button>
        );
      })}
    </div>
  );
}
