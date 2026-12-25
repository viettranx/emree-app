import type { NodeState } from '../../api/localai/internal/flow';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { isPartial, lookOfNode, lookOfRun, tellItems, type Look } from './run-look';

const TONES = { ready: 'bg-success/12 text-success', info: 'bg-info/15 text-info', slow: 'bg-warning/15 text-warning', locked: 'bg-surface-tertiary text-text-secondary', bad: 'bg-error/12 text-error' };

function StateMark({ look: { icon: Icon, tone, turns }, label, small = false }: { look: Look; label: string; small?: boolean }) {
  return (
    <span role="img" tabIndex={small ? undefined : 0} aria-label={label} data-tip={label} className={cn('grid shrink-0 place-items-center', small ? 'size-[22px] rounded-md' : 'size-7 rounded-lg', TONES[tone], !small && FOCUS)}>
      <Icon className={cn('size-3.5 shrink-0', turns && 'animate-spin motion-reduce:animate-none')} aria-hidden />
    </span>
  );
}

export const RunStateIcon = ({ run }: { run: { state: string; code?: string } }) => <StateMark look={lookOfRun(run)} label={t(lookOfRun(run).label)} />;

/** `small`: on the canvas, where the node around it takes the focus. */
export function NodeStateIcon({ state, small }: { state: NodeState; small?: boolean }) {
  const look = lookOfNode(isPartial(state) ? 'skipped' : state.state);
  const label = [t(isPartial(state) ? 'flow.run_partial' : look.label), tellItems(state)].filter(Boolean).join(' · ');
  return <StateMark look={look} label={label} small={small} />;
}
