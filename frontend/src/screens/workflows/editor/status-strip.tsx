import { CircleStop, Hand, TriangleAlert } from 'lucide-react';
import { useRef, useState } from 'react';
import { Button } from '../../../components/button';
import { Dialog } from '../../../components/dialog';
import { IconButton } from '../../../components/icon-button';
import { Spinner } from '../../../components/spinner';
import { t } from '../../../lib/translate';
import { useAction } from '../../../lib/use-action';
import { QuestionCard } from '../question-card';
import { LivePiece, tellNow, useWork } from '../live-work';
import { arePictures } from '../value-parts';
import { lookOfRun } from '../run-look';
import { isActive } from '../run-states';
import { useWorkflows, useWorkflowsStore } from '../workflows-context';
import { AssistStrip } from './assist/assist-strip';
import { useEditor, useEditorStore } from './editor-context';
import { useSeeNode } from './see-node';

const STRIP = 'absolute inset-x-3 top-3 z-10 mx-auto flex w-fit items-center gap-2 rounded-xl border bg-surface-popover py-1.5 pl-3.5 pr-1.5 text-[13px] shadow-[var(--shadow-2)]';

/** The one thing to know about the canvas right now: what waits for the person, how far the run is, or what has to be repaired. */
export function StatusStrip() {
  const store = useEditorStore();
  const workflows = useWorkflowsStore();
  const see = useSeeNode();
  const { busy, run: act } = useAction();
  const [at, setAt] = useState(0);
  const [asking, setAsking] = useState(false);
  const [looking, setLooking] = useState(false);
  const close = useRef<HTMLButtonElement>(null);
  const run = useEditor((state) => state.run);
  const view = useWorkflows((state) => (run ? state.views[run] : undefined));
  const questions = useWorkflows((state) => state.questions).filter((one) => one.run === run);
  const problems = useEditor((state) => state.problems).filter((one) => !one.warning);
  const empty = useEditor((state) => state.history.now.nodes.length === 0);
  const locked = useEditor((state) => state.locked);
  const [question] = questions;
  const work = useWork(run);
  const worker = work && store.state.drawing.cards[work.node];
  const busyNode = work && view?.nodes.find((one) => one.node === work.node);
  const pictures = question && arePictures(question.value) ? (question.value.items ?? []).filter((one) => !one.gap).length : 0;

  if (view && isActive(view.state)) {
    return (
      <>
        <div role="status" className={`${STRIP} ${question ? 'border-warning/50' : 'border-border'}`}>
          {question ? <Hand className="size-4 shrink-0 text-warning" aria-hidden /> : <Spinner />}
          <span className="min-w-0 tabular-nums">{pictures > 0 ? t('flow.pictures_wait', { n: String(pictures) }) : !question && worker && busyNode ? <><b className="font-semibold">{worker.title}</b> · {tellNow(busyNode, worker.group === 'vid')}</> : <>{t(question ? 'flow.run_waiting' : lookOfRun(view).label)}{!question && view.progress > 0 && ` · ${Math.floor(view.progress * 100)}%`}</>}</span>
          {question && <Button size="sm" variant="primary" onClick={() => setAsking(true)}>{t(pictures > 0 ? 'flow.pick_pictures' : 'flow.see')}</Button>}
          {!question && worker && <Button size="sm" onClick={() => setLooking(true)}>{t(worker.group === 'vid' ? 'flow.see_clip' : 'flow.see_large')}</Button>}
          <IconButton size="sm" icon={CircleStop} label={t('flow.stop')} disabled={busy} onClick={() => void act(() => workflows.cancel(view.id))} />
        </div>
        {looking && !question && worker && (
          <Dialog title={worker.title} first={close} onClose={() => setLooking(false)} footer={<Button ref={close} onClick={() => setLooking(false)}>{t('common.close')}</Button>}>
            <LivePiece need={worker.pictures} clip={worker.group === 'vid'} />
          </Dialog>
        )}
        {asking && question && (
          <Dialog wide title={t(pictures > 0 ? 'flow.pick_pictures' : 'flow.run_waiting')} first={close} onClose={() => setAsking(false)} footer={<Button ref={close} onClick={() => setAsking(false)}>{t('common.close')}</Button>}>
            <div className="text-text-primary"><QuestionCard key={`${question.node}:${question.item}`} question={question} title={store.state.drawing.cards[question.node]?.title ?? ''} /></div>
          </Dialog>
        )}
      </>
    );
  }
  if (locked) return <AssistStrip className={STRIP} />;
  if (empty || problems.length === 0) return empty ? <p className={`${STRIP} border-border pr-3.5 text-text-secondary`}>{t('flow.canvas_empty')}</p> : null;
  const next = () => {
    const problem = problems[at % problems.length];
    setAt((at + 1) % problems.length);
    if (problem?.node) see(problem.node);
  };
  return (
    <div role="status" className={`${STRIP} border-warning/50`}>
      <TriangleAlert className="size-4 shrink-0 text-warning" aria-hidden />
      <span className="min-w-0">{t('flow.to_repair', { n: String(problems.length) })}</span>
      <Button size="sm" onClick={next}>{t('flow.see')}</Button>
    </div>
  );
}
