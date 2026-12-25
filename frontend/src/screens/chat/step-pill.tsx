import { Ban, Check, ChevronRight, CircleStop, Clock, ExternalLink, ShieldX, TriangleAlert, Wrench, type LucideIcon } from 'lucide-react';
import { memo, useState, type ReactNode } from 'react';
import { StepState, type Step } from '../../api/localai/internal/agent';
import { ChatService } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { unwrap } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { plainMath } from './plain-math';
import { SCROLL, StepChange } from './step-change';
import { hasChanged, onWeb, plain, splitPath, stepAbout, stepTitle, whyFailed } from './step-text';
import { WebStepDetails } from './web-step-details';
import { isBarred } from './web-step-text';

const QUIET = 'border-border bg-surface-primary dark:bg-surface-secondary';
type Look = readonly [LucideIcon, icon: string, box: string];
const BARRED: Look = [ShieldX, 'text-warning', 'border-warning/40 bg-warning/10'];
const LOOK: Record<StepState, Look> = {
  [StepState.$zero]: [Wrench, 'text-info animate-wobble', 'border-info/35 bg-info/10'],
  [StepState.Running]: [Wrench, 'text-info animate-wobble', 'border-info/35 bg-info/10'],
  [StepState.Waiting]: [Clock, 'text-warning', 'border-warning/40 bg-warning/10 animate-breathing'],
  [StepState.Done]: [Check, 'text-success animate-check-pop', QUIET],
  [StepState.Failed]: [TriangleAlert, 'text-error', 'border-error/30 bg-error/10'],
  [StepState.Denied]: [Ban, 'text-idle', QUIET],
  [StepState.Stopped]: [CircleStop, 'text-idle', QUIET],
};

export const STEP_PILL = 'relative inline-flex min-h-8 max-w-full items-center gap-1.5 rounded-2xl border px-3 py-1 text-[12.5px] shadow-sm';

type FrameProps = { state: StepState; title: string; about: string; beside?: boolean; /** Not a fault: it is not allowed. */ barred?: boolean; /** Its details are seen from the start. */ open?: boolean; /** Its details, when there are any. */ children?: ReactNode };

/** A step in one line. A finished one opens to its details. */
export function StepFrame({ state, title, about, beside = false, barred = false, open = false, children }: FrameProps) {
  const [Icon, tone, box] = barred ? BARRED : LOOK[state];
  const face = (
    <>
      {state === StepState.Running && <span className="animate-shimmer pointer-events-none absolute inset-0 rounded-[inherit]" aria-hidden />}
      <Icon className={cn('size-3.5 shrink-0', tone)} aria-hidden />
      {/* One text, so that it is shortened at its end. In a narrow panel beside a page it takes more lines instead. */}
      <span title={about || undefined} className="min-w-0 truncate text-left [overflow-wrap:anywhere] @max-[360px]:whitespace-normal">
        <span className="font-medium">{title}</span>
        {about && <span className="text-text-secondary"> {about}</span>}
      </span>
    </>
  );
  // Another state is another element, so that the check mark pops once and nothing stays open from before.
  return !children || state === StepState.Running || state === StepState.Waiting
    ? <div key={state} className={cn(STEP_PILL, 'w-fit', box)}>{face}</div>
    : <Unfold key={state} face={face} box={box} beside={beside} start={open}>{children}</Unfold>;
}

/** One use of a tool: what was done with what. Memo: text that is written below it must not draw it again. */
export const StepPill = memo(({ step }: { step: Step }) => {
  const changed = hasChanged(step);
  const web = onWeb(step.tool);
  const details = web ? <WebStepDetails step={step} /> : step.tool !== 'get_time' && <Details step={step} />; // the time stands in the line itself
  const pill = (
    <StepFrame state={step.state} title={stepTitle(step)} about={stepAbout(step)} beside={changed} barred={isBarred(step)} open={web && step.state === StepState.Failed}>
      {(details || step.thinking) && <>{details}<Thought text={step.thinking} /></>}
    </StepFrame>
  );
  if (!changed) return pill;
  return <div className="flex min-w-0 flex-wrap items-start gap-2">{pill}<OpenFile path={step.path} /></div>;
});

/** The details are drawn when they are first asked for: a long chat can hold many whole files. */
function Unfold({ face, box, beside, start, children }: { face: ReactNode; box: string; start: boolean; /** Leaves room for a button while it is folded. */ beside: boolean; children: ReactNode }) {
  const [asked, setAsked] = useState(start);
  return (
    <details open={start} className={cn('think min-w-0 max-w-full', beside && '@min-[300px]:not-open:max-w-[calc(100%-6.5rem)]')}>
      <summary onClick={() => setAsked(true)} className={cn(STEP_PILL, 'cursor-pointer transition-colors hover:bg-surface-tertiary', box, FOCUS)}>
        {face}
        <ChevronRight className="think-arrow size-3 shrink-0 text-text-muted" aria-hidden />
      </summary>
      {asked && <div className="mt-1.5 flex max-w-full flex-col gap-2 rounded-xl border border-border bg-surface-secondary px-3 py-2.5 text-[12.5px]">{children}</div>}
    </details>
  );
}

function Details({ step }: { step: Step }) {
  const { tool, state, path, from, to, total, detail, before, after } = step;
  const { name, place } = splitPath(path);
  const where = tool === 'search_files' || tool === 'list_folder' ? [place, name].filter(Boolean).join(' › ') : place;
  const done = state === StepState.Done;
  const found = detail ? detail.replace(/\n$/, '').split('\n') : [];
  return (
    <>
      {state === StepState.Failed && <p>{whyFailed(step)}</p>}
      <p className="text-text-secondary [overflow-wrap:anywhere]">{t('step.in', { place: where || t('step.all_folders') })}</p>
      {done && tool === 'read_file' && to > 0 && <p className="tabular-nums">{t('step.lines', { from: String(from), to: String(to), total: String(total) })}</p>}
      {done && (tool === 'list_folder' || tool === 'search_files') && <Found names={found} total={total} />}
      {(before || after) && <StepChange step={step} />}
      {done && tool === 'edit_file' && <p className="text-caption text-text-secondary">{t('step.old_kept')}</p>}
    </>
  );
}

/** Here and not as a pill of its own: one before every step would hide what was done. */
function Thought({ text }: { text: string }) {
  if (!text) return null;
  return (
    <section>
      <h4 className="mb-1 font-medium text-text-secondary">{t('step.thinking')}</h4>
      <p tabIndex={0} className={cn(SCROLL, 'whitespace-pre-wrap px-2.5 py-1.5 text-text-secondary [overflow-wrap:anywhere]')}>{plain(plainMath(text))}</p>
    </section>
  );
}

function Found({ names, total }: { names: string[]; total: number }) {
  if (names.length === 0) return <p>{t('step.found_none')}</p>;
  return (
    <ul tabIndex={0} aria-label={t('step.found')} className={cn(SCROLL, 'px-2.5 py-1.5')}>
      {names.map((line, i) => <li key={i} className="[overflow-wrap:anywhere]">{plain(line)}</li>)}
      {total > names.length && <li className="text-text-secondary">{t('step.found_more', { n: String(total - names.length) })}</li>}
    </ul>
  );
}

function OpenFile({ path }: { path: string }) {
  const { busy, run } = useAction();
  return <Button size="sm" icon={ExternalLink} loading={busy} onClick={() => void run(async () => void (await unwrap(ChatService.OpenPath(path), false)))}>{t('step.open_file')}</Button>;
}
