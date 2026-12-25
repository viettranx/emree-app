import { CircleStop, EyeOff, MessageSquare, Plus, RotateCcw, SearchX } from 'lucide-react';
import type { ReactNode } from 'react';
import type { Hit, Reply } from '../../api/localai/internal/knowledge';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { FailureCard } from '../../components/failure-card';
import { Note } from '../../components/note';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { WaitingPill } from '../chat/running-pills';
import { CitedText } from './cited-text';
import type { Exchange } from './knowledge-store';

type Props = {
  exchange: Exchange;
  onShow: (hit: Hit) => void;
  /** Missing while another question is being answered. */
  onAgain?: () => void;
  /** Missing while documents are being added. */
  onAdd?: () => void;
};

/** A question and what the documents say to it. */
export function ExchangeCard({ exchange: { question, outcome }, onShow, onAgain, onAdd }: Props) {
  const again = onAgain && <Button size="sm" icon={RotateCcw} onClick={onAgain}>{t('knowledge.again')}</Button>;
  return (
    <div className="[overflow-wrap:anywhere]">
      <Card title={question} icon={MessageSquare}>
        {outcome.status === 'running' && <Waiting />}
        {outcome.status === 'stopped' && (
          <div className="flex min-h-8 items-center gap-1.5 text-[13px] text-text-secondary">
            <CircleStop className="size-3.5 shrink-0 text-idle" aria-hidden />
            <span className="flex-1">{t('knowledge.stopped')}</span>
            {again}
          </div>
        )}
        {outcome.status === 'failed' && <FailureCard code={outcome.code} again={t('knowledge.again')} other={{ title: t('knowledge.failed_title'), text: outcome.message }}>{again}</FailureCard>}
        {outcome.status === 'done' && <Answer reply={outcome.reply} onShow={onShow} onAdd={onAdd} />}
      </Card>
    </div>
  );
}

function Waiting() {
  return (
    <div className="flex flex-col gap-3.5">
      <WaitingPill label={t('knowledge.asking')} />
      <div className="flex flex-col gap-2.5" aria-hidden>
        {['w-full', 'w-11/12', 'w-3/5'].map((width) => <div key={width} className={`h-4 animate-pulse rounded-lg bg-text-muted/20 ${width}`} />)}
      </div>
    </div>
  );
}

function Answer({ reply: { found, text, sources, dropped }, onShow, onAdd }: { reply: Reply } & Pick<Props, 'onShow' | 'onAdd'>) {
  const left = dropped > 0 && <Quiet>{t('knowledge.dropped', { n: String(dropped) })}</Quiet>;
  if (!found) {
    const near = sources.length > 0; // pieces were found, but no sentence about them could be kept
    return (
      <div className="flex animate-overlay-in flex-col gap-2.5">
        <Note tone="warn" icon={SearchX} title={t(near ? 'knowledge.not_sure' : 'knowledge.not_found')} action={onAdd && <Button size="sm" icon={Plus} onClick={onAdd}>{t('knowledge.add')}</Button>}>{t(near ? 'knowledge.not_sure_text' : 'knowledge.not_found_text')}</Note>
        {near ? <Sources sources={sources} onShow={onShow} /> : left}
      </div>
    );
  }
  return (
    <div className="flex animate-overlay-in flex-col gap-3">
      <CitedText text={text} sources={sources} onShow={onShow} />
      {left}
      <Sources sources={sources} onShow={onShow} />
    </div>
  );
}

function Sources({ sources, onShow }: Pick<Reply, 'sources'> & Pick<Props, 'onShow'>) {
  return (
    <div className="border-t border-border pt-2.5">
      <h4 className="mb-1 text-[13px] font-semibold text-text-secondary">{t('knowledge.sources')}</h4>
      <ol className="-mx-2">
        {sources.map((hit, i) => (
          <li key={hit.piece}>
            <button type="button" onClick={() => onShow(hit)} className={`flex w-full cursor-pointer items-baseline gap-2.5 rounded-lg px-2 py-1.5 text-left text-[13px] leading-5 transition-colors hover:bg-surface-tertiary ${FOCUS}`}>
              <span className="w-4 shrink-0 text-center font-semibold tabular-nums text-text-muted">{i + 1}</span>
              <span className="min-w-0 flex-1"><b className="font-medium">{hit.name}</b>{hit.place && <span className="text-text-secondary"> ·{'\u00a0'}{hit.place}</span>}</span>
            </button>
          </li>
        ))}
      </ol>
    </div>
  );
}

const Quiet = ({ children }: { children: ReactNode }) => (
  <p className="flex items-start gap-1.5 text-[12.5px] leading-[18px] text-text-muted"><EyeOff className="mt-0.5 size-3.5 shrink-0" aria-hidden />{children}</p>
);
