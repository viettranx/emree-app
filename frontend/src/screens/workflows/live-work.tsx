import type { Manifest, NodeState, RunView } from '../../api/localai/internal/flow';
import type { Moved } from '../../api/localai/internal/fashion';
import { Card } from '../../components/card';
import { t } from '../../lib/translate';
import { useFashion } from '../fashion/fashion-context';
import { LivePicture, Stages, type Work } from '../fashion/live-picture';
import { Frame } from '../fashion/picture';
import { manifestOf, titleOf, type Graph, type Manifests } from './graph';

/** The picture or clip that is made for a run right now, and by which node. */
export function useWork(run: string | null | undefined): { node: string; now: Moved } | null {
  const now = useFashion((state) => state.now);
  const [place, node] = (now.place ?? '').split('/');
  return run && place === run && node ? { node, now } : null;
}
export function useWorkOf(run: string | null | undefined, node: string): Moved | null {
  const work = useWork(run);
  return work?.node === node ? work.now : null;
}

export const isClip = (manifest: Manifest | undefined) => manifest?.group === 'vid';
/** The one in work, counted from 1. */
const nth = ({ items, done, failed }: NodeState) => ({ n: String(Math.min(done + failed + 1, items ?? 1)), all: String(items ?? 1) });
export const tellNow = (state: NodeState, clip: boolean) => t(clip ? 'flow.now_clip' : 'flow.now_picture', nth(state));

/** "Ảnh 3/3 · Đang vẽ, bước 4 trên 6" */
export function tellWork(now: Moved, state: NodeState, need: string, clip: boolean): string {
  const reading = clip ? 'fashion.film_read' : need === 'fashion' ? 'fashion.stage_read' : 'picture.stage_read';
  const steps = { step: String(now.step), of: String(now.of) };
  const doing = now.stage === 'draw' && now.of > 0 ? t(clip ? 'fashion.film_step_of' : 'fashion.step_of', steps) : t(now.stage === 'load' ? 'fashion.stage_load' : now.stage === 'finish' ? 'fashion.finishing' : reading);
  return `${t(clip ? 'flow.work_clip' : 'flow.work_picture', nth(state))} · ${doing}`;
}

/** The picture in work, large, getting clearer with every step. */
export function LivePiece({ need, clip }: { need: string; clip: boolean }) {
  const now = useFashion((state) => state.now);
  const work: Work = clip ? 'film' : need === 'fashion' ? 'dress' : 'draw';
  return (
    <div className="flex flex-col items-center gap-3.5 text-text-primary">
      <Frame shape={work === 'draw' ? 'aspect-square' : undefined} className="w-full max-w-80"><LivePicture id={now.id} work={work} whole={work === 'draw'} /></Frame>
      {now.id && <Stages now={now} work={work} />}
    </div>
  );
}

export function LiveCard({ graph, manifests, view }: { graph: Graph; manifests: Manifests; view: RunView }) {
  const work = useWork(view.id);
  const node = graph.nodes.find(({ id }) => id === work?.node);
  const state = view.nodes.find((one) => one.node === work?.node);
  if (!node || !state) return null;
  const manifest = manifestOf(node, manifests);
  return <Card title={`${titleOf(node, manifests)} · ${tellNow(state, isClip(manifest))}`}><LivePiece need={manifest?.can.pictures ?? ''} clip={isClip(manifest)} /></Card>;
}
