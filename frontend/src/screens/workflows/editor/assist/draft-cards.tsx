import { Check, CircleSlash, Undo2 } from 'lucide-react';
import { Button } from '../../../../components/button';
import { t } from '../../../../lib/translate';
import { useAction } from '../../../../lib/use-action';
import { TextBubble } from '../../../chat/text-bubble';
import { useWorkflowsStore } from '../../workflows-context';
import type { WorkflowsView } from '../../workflows-view';
import { useEditor, useEditorStore } from '../editor-context';
import type { EditorState } from '../editor-store';
import { useAssistStore } from './assist-context';
import type { Proposal } from './assist-store';
import { ChangeCard } from './change-card';
import { ProblemNotes } from './problem-notes';

const count = (list: readonly unknown[]) => ({ n: String(list.length) });

/** A draft that waits: what is different, and whether it is taken. */
export function ProposalCard({ proposal, onOpen }: { proposal: Proposal; onOpen: (view: WorkflowsView) => void }) {
  const store = useAssistStore();
  const editor = useEditorStore();
  const workflows = useWorkflowsStore();
  const { busy, run } = useAction();
  const builtIn = useEditor((state) => state.readOnly);
  const { graph, changes, problems, fresh } = proposal;
  // A built-in workflow stays as it is. The conversation goes on beside the new one.
  const keep = () => void run(async () => {
    const name = graph.name === editor.graph.name ? t('flow.copy_name', { name: graph.name }) : graph.name;
    const id = await workflows.saveAs(graph, name);
    onOpen({ name: 'edit', id, talk: [...store.state.said, { kind: 'taken', draft: proposal, own: true }] });
  });
  return (
    <>
      <ChangeCard title={fresh ? t('assist.fresh', count(graph.nodes)) : t('assist.changes', count(changes))} changes={changes} graph={graph}>
        <Button size="sm" variant="ghost" disabled={busy} onClick={store.drop}>{t('assist.drop')}</Button>
        <Button size="sm" variant="primary" icon={Check} loading={busy} onClick={builtIn ? keep : store.take}>{t(builtIn ? 'assist.keep_own' : 'assist.take')}</Button>
      </ChangeCard>
      <ProblemNotes problems={problems} />
    </>
  );
}

/** Whether a draft that was taken is what the workflow is now, lies further back, or was undone. */
function standing({ history: { now, past } }: EditorState, { graph: { nodes } }: Proposal): 'newest' | 'earlier' | 'undone' {
  // Storing gives a graph a new number, but its list of nodes stays the same one.
  if (now.nodes === nodes) return past.at(-1)?.nodes === nodes ? 'earlier' : 'newest';
  return past.some((one) => one.nodes === nodes) ? 'earlier' : 'undone';
}

/** A draft that was taken. `newest`: nothing was said since. */
export function TakenCard({ draft, own, newest }: { draft: Proposal; own: boolean; newest: boolean }) {
  const editor = useEditorStore();
  const stands = useEditor((state) => (own ? 'earlier' : standing(state, draft)));
  const known = useEditor((state) => state.problems);
  const { graph, changes, problems, fresh } = draft;
  if (stands === 'undone') return <Undone />;
  const left = problems.filter((one) => known.some((other) => other.code === one.code && other.node === one.node && other.port === one.port));
  const title = own ? t('assist.kept_own') : fresh ? t('assist.made', count(graph.nodes)) : t('assist.taken', count(changes));
  return (
    <>
      <ChangeCard title={title} changes={changes} graph={graph} brief>
        {stands === 'newest' && <Button size="sm" variant="ghost" icon={Undo2} onClick={editor.undo}>{t('flow.undo')}</Button>}
      </ChangeCard>
      {newest && <ProblemNotes problems={left} />}
      {newest && left.length === 0 && <TextBubble text={t('assist.try_it')} />}
    </>
  );
}

const Quiet = ({ icon: Icon, text }: { icon: typeof Undo2; text: string }) => <p className="flex items-center gap-1.5 text-[13px] text-text-secondary"><Icon className="size-3.5 shrink-0 text-idle" aria-hidden />{text}</p>;
const Undone = () => <Quiet icon={Undo2} text={t('assist.undone')} />;
export const Dropped = () => <Quiet icon={CircleSlash} text={t('assist.dropped')} />;
