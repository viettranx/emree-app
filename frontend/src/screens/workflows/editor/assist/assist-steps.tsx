import { Check, TriangleAlert } from 'lucide-react';
import { StepState } from '../../../../api/localai/internal/agent';
import { State, type Answer, type Step } from '../../../../api/localai/internal/flow/assist';
import { t, type TextKey } from '../../../../lib/translate';
import { StepFrame } from '../../../chat/step-pill';

const TOOLS = ['find', 'start_from', 'add', 'remove', 'connect', 'disconnect', 'change', 'rename', 'check'] as const;
const known = (tool: string) => TOOLS.find((one) => one === tool) ?? 'other';
/** Where "Chưa … được" would sound wrong. */
const FAILED: Record<string, TextKey> = { find: 'assist.failed_find', check: 'assist.failed_check' };

const stateOf = (step: Step) => (step.state === 'running' ? StepState.Running : step.state === 'failed' ? StepState.Failed : StepState.Done);
export const isRunning = (step: Step) => stateOf(step) === StepState.Running;

function titleOf(step: Step): string {
  const state = stateOf(step);
  const tool = known(step.tool);
  if (state === StepState.Failed) return t(FAILED[tool] ?? 'assist.failed', { act: t(`assist.act_${tool}`) });
  return t(state === StepState.Running ? `assist.doing_${tool}` : `assist.did_${tool}`);
}

function aboutOf({ tool, name, to }: Step): string {
  if (to) return t('assist.wire', { from: name, to });
  return tool === 'find' && name ? t('step.query', { name }) : name;
}

/** What the assistant does, one step after the other. */
export const LiveSteps = ({ steps }: { steps: Step[] }) => steps.map((step) => <StepFrame key={step.n} state={stateOf(step)} title={titleOf(step)} about={aboutOf(step)} />);

function sumUp({ state, steps, changes, problems }: Answer): [StepState, title: string, about: string] {
  if (state === State.Failed) return [StepState.Failed, t('assist.not_built'), t('assist.untouched')];
  if (state === State.Stopped) return [StepState.Stopped, t('assist.stopped'), t('assist.untouched')];
  if (changes.length > 0) return [StepState.Done, t('assist.built'), t('assist.changes', { n: String(changes.length) })];
  const checked = steps.length > 0 && steps.every(({ tool }) => tool === 'check');
  const wrong = problems.filter((one) => !one.warning).length;
  return [StepState.Done, t(checked ? 'assist.checked' : 'assist.looked'), wrong > 0 ? t('assist.to_repair', { n: String(wrong) }) : ''];
}

/** The steps of an answer that has ended, in one line that opens to all of them. */
export function PastSteps({ answer }: { answer: Answer }) {
  const [state, title, about] = sumUp(answer);
  const { steps } = answer;
  return (
    <StepFrame state={state} title={title} about={about}>
      {steps.length > 0 && (
        <ul className="flex flex-col gap-1">
          {steps.map((step) => {
            const failed = stateOf(step) === StepState.Failed;
            const Icon = failed ? TriangleAlert : Check;
            return (
              <li key={step.n} className="flex items-start gap-2 [overflow-wrap:anywhere]">
                <Icon className={`mt-0.5 size-3.5 shrink-0 ${failed ? 'text-warning' : 'text-success'}`} aria-hidden />
                <span className="min-w-0"><span className="font-medium">{titleOf({ ...step, state: failed ? 'failed' : 'done' })}</span> <span className="text-text-secondary">{aboutOf(step)}</span></span>
              </li>
            );
          })}
        </ul>
      )}
    </StepFrame>
  );
}
