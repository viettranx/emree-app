import { lazy, Suspense, type ReactNode } from 'react';
import { Loading } from '../../components/call-state';
import { Segmented } from '../../components/segmented';
import { PagePanel } from '../../layout/page-panel';
import { t } from '../../lib/translate';
import { UseWorkflow } from './use-workflow';
import { useWorkflows } from './workflows-context';
import { WorkflowsList } from './workflows-list';
import { WORKFLOWS_LIST, type WorkflowsView } from './workflows-view';

/** The canvas is large, so it is only fetched when somebody opens it. */
const Editor = lazy(() => import('./editor/editor-screen'));

type Props = { view: WorkflowsView; /** Asks first when work could be lost. */ onOpen: (view: WorkflowsView) => void };

export function WorkflowsScreen({ view, onOpen }: Props) {
  const back = () => onOpen(WORKFLOWS_LIST);
  if (view.name === 'list') return <WorkflowsList onOpen={onOpen} />;
  const { id, name } = view;
  const tabs = <Tabs id={id} now={name} onChange={(to) => onOpen({ name: to, id })} />;
  if (name === 'use') return <UseWorkflow key={id} id={id} run={view.run} tabs={tabs} onBack={back} onRun={(run) => onOpen({ name, id, run })} />;
  return (
    <Suspense fallback={<PagePanel title={t('flow.title')} onBack={back}><Loading /></PagePanel>}>
      <Editor key={id} id={id} talk={view.talk} tabs={tabs} onBack={back} onOpen={onOpen} />
    </Suspense>
  );
}

function Tabs({ id, now, onChange }: { id: string; now: 'use' | 'edit'; onChange: (to: 'use' | 'edit') => void }): ReactNode {
  // A built-in workflow can only be looked at.
  const fixed = useWorkflows(({ list }) => list.status === 'ready' && list.data.some((one) => one.id === id && one.source === 'builtin'));
  return <Segmented label={t('flow.mode')} options={[{ value: 'use', label: t('flow.use') }, { value: 'edit', label: t(fixed ? 'flow.look' : 'flow.edit') }]} value={now} onChange={onChange} />;
}
