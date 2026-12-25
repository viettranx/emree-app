import { Check, CircleDashed, CircleOff, CircleStop, Clock, Hand, LoaderCircle, Pin, RotateCw, SkipForward, Split, TriangleAlert, X, type LucideIcon } from 'lucide-react';
import type { NodeState } from '../../api/localai/internal/flow';
import { t, type TextKey } from '../../lib/translate';

type Tone = 'ready' | 'info' | 'slow' | 'locked' | 'bad';
export type Look = { icon: LucideIcon; tone: Tone; label: TextKey; turns?: boolean };

const RUNS: Record<string, Look> = {
  queued: { icon: Clock, tone: 'info', label: 'flow.run_queued' },
  running: { icon: LoaderCircle, tone: 'info', label: 'flow.run_running', turns: true },
  waiting_confirm: { icon: Hand, tone: 'slow', label: 'flow.run_waiting' },
  interrupted: { icon: TriangleAlert, tone: 'slow', label: 'flow.run_interrupted' },
  done: { icon: Check, tone: 'ready', label: 'flow.run_done' },
  failed: { icon: X, tone: 'bad', label: 'flow.run_failed' },
  cancelled: { icon: CircleStop, tone: 'info', label: 'flow.run_cancelled' },
};
const PARTIAL: Look = { icon: TriangleAlert, tone: 'slow', label: 'flow.run_partial' };
const UNKNOWN: Look = { icon: CircleDashed, tone: 'info', label: 'flow.node_waiting' };
/** Done with a code means: finished, but not everything worked. */
export const lookOfRun = ({ state, code }: { state: string; code?: string }): Look => (state === 'done' && code ? PARTIAL : (RUNS[state] ?? UNKNOWN));

const NODES: Record<string, Look> = {
  waiting: UNKNOWN,
  running: { icon: LoaderCircle, tone: 'info', label: 'flow.node_running', turns: true },
  asking: { icon: Hand, tone: 'slow', label: 'flow.node_asking' },
  done: { icon: Check, tone: 'ready', label: 'flow.node_done' },
  cached: { icon: RotateCw, tone: 'ready', label: 'flow.node_cached' },
  pinned: { icon: Pin, tone: 'info', label: 'flow.node_pinned' },
  failed: { icon: X, tone: 'bad', label: 'flow.node_failed' },
  skipped: { icon: SkipForward, tone: 'slow', label: 'flow.node_skipped' },
  off: { icon: CircleOff, tone: 'locked', label: 'flow.node_off' },
  bypassed: { icon: Split, tone: 'locked', label: 'flow.node_bypassed' },
};
export const lookOfNode = (state: string): Look => NODES[state] ?? UNKNOWN;
/** Done, with things in it that failed. */
export const isPartial = ({ state, failed }: NodeState) => failed > 0 && state !== 'failed';

export const hasOutput = (state: string | undefined) => state === 'done' || state === 'cached' || state === 'pinned';
/** "3/12 mục", for a node that does its work once for each thing. */
export const tellItems = ({ items, done, failed }: NodeState) => (items === null || items === undefined ? '' : t(failed > 0 ? 'flow.items_failed' : 'flow.items', { done: String(done), all: String(items), failed: String(failed) }));
