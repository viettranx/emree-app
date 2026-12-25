import { ChevronRight, ListChecks } from 'lucide-react';
import { Fragment } from 'react';
import { StepState, type Step } from '../../api/localai/internal/agent';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { StepApproval } from './step-approval';
import { STEP_PILL, StepPill } from './step-pill';
import { askSpoken, hasChanged, isActive, onWeb } from './step-text';
import { TextBubble } from './text-bubble';
import type { OnAllow } from './use-answer-step';
import { WebApproval } from './web-approval';

/** More than this many are folded into one line when the answer is complete. */
const FEW = 3;

type Props = { steps: Step[]; seq: number; writing: boolean; onAllow: OnAllow };

/** What was done with files and on the web on the way to an answer, in its order. */
export function AnswerSteps({ steps, seq, writing, onAllow }: Props) {
  if (!writing) return <PastSteps steps={steps} />;
  const waiting = steps.find(({ state }) => state === StepState.Waiting);
  const ask = (step: Step) => {
    const Card = onWeb(step.tool) ? WebApproval : StepApproval;
    return <Card step={step} onAnswer={(answer) => onAllow(seq, step.n, answer)} />;
  };
  return (
    <>
      {/* Always there, so that a screen reader notices when it gets words. */}
      <span role="status" className="sr-only">{waiting && askSpoken(waiting)}</span>
      {steps.map((step) => (
        <Fragment key={step.n}>
          {step.text && <TextBubble text={step.text} />}
          <StepPill step={step} />
          {step.state === StepState.Waiting && ask(step)}
        </Fragment>
      ))}
    </>
  );
}

/** The steps of an answer that has ended. Nothing can be waiting or running in it any more, whatever was stored. */
function PastSteps({ steps }: { steps: Step[] }) {
  const past = steps.map((step) => (isActive(step) ? { ...step, state: StepState.Stopped } : step));
  const quiet = past.filter((step) => !hasChanged(step)).length;
  if (past.length <= FEW || quiet < 2) return past.map((step) => <Fragment key={step.n}>{step.text && <TextBubble text={step.text} />}<StepPill step={step} /></Fragment>);
  return (
    <>
      <details className="think min-w-0 max-w-full">
        <summary className={cn(STEP_PILL, 'cursor-pointer border-border bg-surface-secondary/70 font-medium text-text-secondary transition-colors hover:bg-surface-tertiary hover:text-text-primary', FOCUS)}>
          <ListChecks className="size-3.5 shrink-0 text-text-muted" aria-hidden />
          {t('step.folded', { n: String(quiet) })}
          <ChevronRight className="think-arrow size-3 shrink-0 text-text-muted" aria-hidden />
        </summary>
        <div className="mt-2 flex flex-col items-start gap-2 border-l-2 border-border py-0.5 pl-3.5">
          {past.map((step) => !hasChanged(step) && <StepPill key={step.n} step={step} />)}
        </div>
      </details>
      {inSight(past).map((part, i) => (typeof part === 'string' ? <TextBubble key={i} text={part} /> : <StepPill key={i} step={part} />))}
    </>
  );
}

/** What is never folded away: the words for the person, and the files that are different now. */
function inSight(steps: Step[]): (string | Step)[] {
  const parts: (string | Step)[] = [];
  for (const step of steps) {
    const last = parts.at(-1);
    if (step.text && typeof last === 'string') parts[parts.length - 1] = `${last}\n\n${step.text}`;
    else if (step.text) parts.push(step.text);
    if (hasChanged(step)) parts.push(step);
  }
  return parts;
}
