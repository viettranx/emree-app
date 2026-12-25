import { CircleStop, Copy, Languages as LanguagesIcon, Square, TriangleAlert } from 'lucide-react';
import { Fragment, type ReactNode } from 'react';
import type { TextResult } from '../../api/localai/internal/workflows/translate';
import { Button } from '../../components/button';
import { Caret } from '../../components/caret';
import { FailureCard } from '../../components/failure-card';
import { Pill } from '../../components/pill';
import { cn } from '../../lib/class-names';
import { useCopyText } from '../../lib/copy-text';
import { t } from '../../lib/translate';
import { WaitingPill } from '../chat/running-pills';
import { IssueList } from './issue-list';
import { languageName } from './languages';
import type { Parts } from './text-store';
import { useChoices, useText, useTextStore } from './translate-context';

const PANE = 'flex min-w-0 flex-col rounded-[var(--radius-panel)] border border-border bg-surface-primary shadow-[var(--shadow-1)] dark:bg-surface-secondary';

/** Source on the left, translation on the right; one above the other in a narrow window. */
export function TextTab() {
  return (
    <div className="grid gap-3 min-[1180px]:grid-cols-2">
      <SourcePane />
      <ResultPane />
    </div>
  );
}

function SourcePane() {
  const store = useTextStore();
  const text = useText();
  const { draft, setDraft, languages } = useChoices();
  const running = text.status === 'running';
  return (
    <section className={`${PANE} transition-colors focus-within:border-accent/45`} aria-label={t('translate.source')}>
      <textarea
        value={draft}
        readOnly={running}
        onChange={(event) => setDraft(event.target.value)}
        placeholder={t('translate.placeholder')}
        aria-label={t('translate.source')}
        className="min-h-44 w-full flex-1 resize-none bg-transparent px-4 py-3.5 leading-7 outline-none placeholder:text-text-muted min-[1180px]:min-h-[340px]"
      />
      <Foot>
        <span className="flex-1" />
        {running ? (
          <Button icon={Square} disabled={!text.id} onClick={store.stop}>{t('translate.stop')}</Button>
        ) : (
          <Button variant="primary" icon={LanguagesIcon} disabled={!draft.trim()} onClick={() => void store.start(draft, languages)}>{t('translate.start')}</Button>
        )}
      </Foot>
    </section>
  );
}

function ResultPane() {
  const text = useText();
  return (
    <section className={PANE} aria-label={t('translate.result')} aria-busy={text.status === 'running'}>
      {text.status === 'idle' && <p className="grid flex-1 place-items-center px-6 py-10 text-center text-text-muted">{t('translate.nothing_yet')}</p>}
      {text.status === 'running' && <Running parts={text.parts} />}
      {text.status === 'done' && <Done result={text.result} />}
      {text.status === 'failed' && (
        <div className="flex flex-col gap-3 p-4">
          {text.code === 'stopped' ? (
            <span className="inline-flex items-center gap-1.5 text-[13px] text-text-secondary">
              <CircleStop className="size-3.5 shrink-0 text-idle" aria-hidden />
              {t(Object.keys(text.parts).length ? 'translate.stopped_part' : 'translate.stopped')}
            </span>
          ) : (
            <FailureCard code={text.code} again={t('translate.start')} other={{ title: t('translate.failed_title'), text: text.message }} />
          )}
          <Paragraphs parts={text.parts} muted />
        </div>
      )}
    </section>
  );
}

function Running({ parts }: { parts: Parts }) {
  const started = Object.keys(parts).length > 0;
  return (
    <div className="flex flex-1 flex-col gap-4 px-4 py-3.5">
      {started ? (
        <Paragraphs parts={parts} writing />
      ) : (
        <>
          <WaitingPill label={t('translate.preparing')} />
          <div className="flex flex-col gap-2.5" aria-hidden>
            {['w-full', 'w-11/12', 'w-3/5'].map((width) => <div key={width} className={`h-4 animate-pulse rounded-lg bg-text-muted/20 ${width}`} />)}
          </div>
        </>
      )}
    </div>
  );
}

/** Laid out like the finished text, with the empty lines of the source, so that nothing moves when the checked text takes its place. */
function Paragraphs({ parts, writing = false, muted = false }: { parts: Parts; writing?: boolean; muted?: boolean }) {
  const { draft } = useChoices();
  const all = Object.entries(parts); // numbers as keys come in rising order
  if (all.length === 0) return null;
  const breaks = breaksOf(draft);
  return (
    <p className={cn(WRITTEN, muted && 'text-text-secondary')}>
      {all.map(([paragraph, text], i) => <Fragment key={paragraph}>{i > 0 && (breaks[Number(paragraph)] ?? '\n')}{text}</Fragment>)}
      {writing && <Caret />}
    </p>
  );
}

const WRITTEN = 'text-wrap whitespace-pre-wrap leading-7 [overflow-wrap:anywhere]';

/** The line ends before each line that has text; Go counts paragraphs the same way. */
function breaksOf(source: string): string[] {
  const out: string[] = [];
  let ends = '';
  for (const line of source.split(/\r\n?|\n/)) {
    if (line.trim()) {
      out.push(ends);
      ends = '';
    }
    ends += '\n';
  }
  return out;
}

function Done({ result }: { result: TextResult }) {
  const copy = useCopyText();
  const { source } = useChoices().languages;
  return (
    <>
      <div className="flex flex-1 flex-col gap-3 px-4 py-3.5">
        <p className={WRITTEN}>{result.text}</p>
        <IssueList
          tone="warn"
          icon={TriangleAlert}
          title={t('issue.failed_title', { n: String(result.failed.length) })}
          text={t('issue.failed_text_pasted')}
          issues={result.failed}
          reasons
        />
      </div>
      <Foot>
        <span className="min-w-0 flex-1">{!source && result.source && <Pill>{t('translate.found', { language: languageName(result.source) })}</Pill>}</span>
        <Button icon={Copy} onClick={() => void copy(result.text)}>{t('translate.copy')}</Button>
      </Foot>
    </>
  );
}

const Foot = ({ children }: { children: ReactNode }) => <div className="flex items-center gap-2 border-t border-border px-3 py-2.5">{children}</div>;
