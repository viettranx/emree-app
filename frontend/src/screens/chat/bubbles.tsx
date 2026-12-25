import type { ReactNode } from 'react';
import type { Source, Step } from '../../api/localai/internal/agent';
import { t } from '../../lib/translate';
import { AnswerSteps } from './answer-steps';
import { Citations, SourceList } from './cite';
import { Doubts } from './doubted';
import { mergeSteps, type LiveAnswer } from './live-answer';
import { plainMath } from './plain-math';
import { ThinkingPill, WaitingPill } from './running-pills';
import { callingText, isActive } from './step-text';
import { sourcesSoFar } from './web-step-text';
import { TextBubble } from './text-bubble';
import type { OnAllow } from './use-answer-step';

/** What the person said. */
export function PersonBubble({ children }: { children: ReactNode }) {
  return (
    <div className="max-w-[80%] rounded-[14px_14px_4px_14px] border border-accent/25 bg-accent/10 px-3.5 py-2.5 shadow-sm">
      <span className="sr-only">{t('chat.you')}</span>
      <p className="flow-root whitespace-pre-wrap leading-7 [overflow-wrap:anywhere]">{children}</p>
    </div>
  );
}

type AnswerProps = {
  /** Who answers. */
  name: string;
  seq: number;
  /** What is stored of it, or nothing yet. */
  text?: string;
  thinking?: string;
  steps?: Step[];
  sources?: Source[];
  doubts?: string[];
  /** Opens one of them in the browser. Left out where the answer is not stored. */
  onOpenSource?: (source: Source) => void;
  writing: boolean;
  live?: LiveAnswer;
  /** How long it was thought about, when that is known. */
  seconds?: number;
  onAllow: OnAllow;
  children?: ReactNode;
};

const NONE: string[] = [];

/** What an assistant says, from the first sign of life to the finished text. `children` stand below it. */
export function AnswerBody({ name, seq, writing, live, seconds, onAllow, onOpenSource, children, ...stored }: AnswerProps) {
  const said = live?.text ?? stored.text ?? '';
  const text = said.trim() ? said : '';
  const thinking = live?.thinking ?? stored.thinking ?? '';
  const steps = mergeSteps(stored.steps ?? [], live?.steps);
  const sources = writing ? sourcesSoFar(steps) : (stored.sources ?? []);
  const calling = live?.calling ?? '';
  const growing = writing && !calling;
  const idle = growing && !text && !thinking && !steps.some(isActive);
  return (
    <Citations value={{ sources, open: writing ? undefined : onOpenSource }}>
      <div className="@container flex min-w-0 flex-1 flex-col items-stretch gap-2">
        <span className="sr-only">{name}</span>
        <AnswerSteps steps={steps} seq={seq} writing={writing} onAllow={onAllow} />
        {thinking && <ThinkingPill text={plainMath(thinking)} since={growing && !text ? (live?.thinkingSince ?? null) : null} seconds={live?.seconds ?? seconds ?? null} />}
        {text && <Doubts value={writing ? NONE : (stored.doubts ?? NONE)}><TextBubble text={text} writing={growing} /></Doubts>}
        {writing && calling && <WaitingPill label={callingText(calling)} />}
        {idle && <WaitingPill label={steps.length ? t('step.next') : undefined} />}
        {!writing && <SourceList />}
        {children}
      </div>
    </Citations>
  );
}
