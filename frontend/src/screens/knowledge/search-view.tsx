import { FileText, Search, SearchX, X } from 'lucide-react';
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { KnowledgeService } from '../../api/localai/internal/api';
import type { Hit } from '../../api/localai/internal/knowledge';
import { LoadFailed } from '../../components/call-state';
import { IconButton } from '../../components/icon-button';
import { FOCUS } from '../../lib/class-names';
import { messageOf, unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { markWords, readable, shortened } from './found-words';
import { MarkedText } from './marked-text';

type Found = { search: string } & ({ hits: Hit[] } | { problem: string });
type Props = { set: string; onShow: (hit: Hit, search: string) => void; onClose: () => void };

const PAUSE = 200;

/** Finds words, and writes nothing: no model is needed for it. */
export function SearchView({ set, onShow, onClose }: Props) {
  const [text, setText] = useState('');
  const [found, setFound] = useState<Found | null>(null);
  const [tries, setTries] = useState(0);
  const field = useRef<HTMLInputElement>(null);
  const search = text.trim();

  // Asks Go after a short pause in the typing. What comes for an earlier text is dropped.
  useEffect(() => {
    if (!search) return;
    let call: ReturnType<typeof KnowledgeService.Search> | undefined;
    let late = false;
    const timer = setTimeout(async () => {
      call = KnowledgeService.Search(set, search);
      let next: Found;
      try {
        next = { search, hits: await unwrap<Hit[]>(call, []) };
      } catch (error) {
        next = { search, problem: messageOf(error) };
      }
      if (!late) setFound(next);
    }, PAUSE);
    return () => {
      late = true;
      clearTimeout(timer);
      call?.cancel();
    };
  }, [set, search, tries]);

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === 'Escape' && !event.nativeEvent.isComposing) onClose();
  };
  const clear = () => {
    setText('');
    field.current?.focus();
  };
  return (
    <section aria-label={t('knowledge.search_title')} className="flex flex-col gap-3">
      <div>
        <h2 className="text-[17px] font-semibold">{t('knowledge.search_title')}</h2>
        <p className="mt-0.5 text-[13px] leading-5 text-text-secondary">{t('knowledge.search_text')}</p>
      </div>
      <label className="flex h-11 items-center gap-2.5 rounded-xl border border-border bg-surface-primary pl-3.5 pr-1.5 transition-colors focus-within:border-accent dark:bg-surface-secondary">
        <Search className="size-4 shrink-0 text-text-muted" aria-hidden />
        <input ref={field} autoFocus value={text} onChange={(event) => setText(event.target.value)} onKeyDown={onKeyDown} placeholder={t('knowledge.search_placeholder')} aria-label={t('knowledge.search_title')} spellCheck={false} className="min-w-0 flex-1 bg-transparent text-[15px] outline-none placeholder:text-text-muted" />
        {text && <IconButton size="sm" icon={X} label={t('knowledge.search_clear')} onClick={clear} />}
      </label>
      {search && found && ('problem' in found ? <LoadFailed message={found.problem} onRetry={() => setTries(tries + 1)} /> : <Hits hits={found.hits} search={found.search} onShow={onShow} />)}
    </section>
  );
}

function Hits({ hits, search, onShow }: { hits: Hit[]; search: string; onShow: Props['onShow'] }) {
  // A piece has about a thousand letters and there are twenty, so they are not divided again with every letter that is typed.
  const texts = useMemo(() => hits.map(({ text }) => shortened(markWords(readable(text), search))), [hits, search]);
  if (hits.length === 0) {
    return (
      <p role="status" className="flex items-start gap-2 text-[13px] leading-5 text-text-secondary [overflow-wrap:anywhere]">
        <SearchX className="mt-0.5 size-4 shrink-0 text-text-muted" aria-hidden />
        {t('knowledge.search_none', { text: search })}
      </p>
    );
  }
  return (
    <>
      <p role="status" className="text-caption text-text-secondary">{t('knowledge.search_count', { n: String(hits.length) })}</p>
      <ul className="flex flex-col gap-2.5">
        {hits.map((hit, i) => (
          <li key={hit.piece}>
            <button type="button" onClick={() => onShow(hit, search)} className={`flex w-full cursor-pointer flex-col rounded-xl border border-border bg-surface-primary p-3.5 text-left transition-colors [overflow-wrap:anywhere] hover:border-text-muted dark:bg-surface-secondary ${FOCUS}`}>
              <span className="flex w-full items-start gap-2">
                <FileText className="mt-0.5 size-4 shrink-0 text-text-muted" aria-hidden />
                <span className="min-w-0 flex-1 leading-5"><b className="font-semibold">{hit.name}</b>{hit.place && <span className="text-[13px] text-text-secondary"> ·{'\u00a0'}{hit.place}</span>}</span>
              </span>
              <span className="mt-1 text-[13px] leading-5 text-text-secondary"><MarkedText parts={texts[i] ?? []} /></span>
            </button>
          </li>
        ))}
      </ul>
    </>
  );
}
