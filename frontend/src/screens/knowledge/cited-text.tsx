import type { Hit } from '../../api/localai/internal/knowledge';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';

export const whereOf = ({ name, place }: Hit) => (place ? `${name}, ${place}` : name);

type Props = { text: string; sources: Hit[]; onShow: (hit: Hit) => void };

/** The words of an answer with a small button for each [n]. They come from a model that read somebody's files, so nothing in them is ever read as a page. */
export function CitedText({ text, sources, onShow }: Props) {
  return (
    <div className="flex flex-col gap-1.5 text-[15px] leading-[1.75] [overflow-wrap:anywhere]">
      {text.split('\n').filter((line) => line.trim()).map((line, i) => {
        const item = /^\s*[-*•]\s+/.exec(line);
        const words = <CitedLine line={line.slice(item?.[0].length ?? 0)} sources={sources} onShow={onShow} />;
        if (!item) return <p key={i}>{words}</p>;
        return <p key={i} className="relative pl-5 before:absolute before:left-1 before:top-[11px] before:size-1.5 before:rounded-full before:bg-text-muted">{words}</p>;
      })}
    </div>
  );
}

function CitedLine({ line, sources, onShow }: { line: string } & Omit<Props, 'text'>) {
  // Models like to make words bold with stars, which are only noise here.
  const parts = line.replace(/\*\*(.+?)\*\*/g, '$1').split(/(\s*\[\d+\])/);
  return parts.map((part, i) => {
    const n = Number(/^\s*\[(\d+)\]$/.exec(part)?.[1]);
    const hit = sources[n - 1];
    // The space that cannot break keeps the number on the line of its sentence.
    return hit ? <span key={i}>{'\u00a0'}<Citation n={n} hit={hit} onShow={onShow} /></span> : part;
  });
}

function Citation({ n, hit, onShow }: { n: number; hit: Hit; onShow: (hit: Hit) => void }) {
  return (
    <button
      type="button"
      onClick={() => onShow(hit)}
      data-tip={whereOf(hit)}
      aria-label={t('knowledge.source', { n: String(n), name: whereOf(hit) })}
      className={`inline-grid h-5 min-w-5 cursor-pointer place-items-center rounded-md bg-surface-tertiary px-1 align-[1px] text-[12px] font-semibold leading-none tabular-nums text-text-secondary transition-colors hover:bg-accent-fill hover:text-on-accent ${FOCUS}`}
    >
      {n}
    </button>
  );
}
