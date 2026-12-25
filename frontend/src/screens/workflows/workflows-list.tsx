import { Box, FileInput, Plus, UserRound, Workflow, type LucideIcon } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { WorkflowView } from '../../api/localai/internal/api';
import type { Info } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Empty } from '../../components/empty';
import { useToast } from '../../components/toast';
import { PagePanel } from '../../layout/page-panel';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { CreateDialog } from './create-dialog';
import { ImportDialog } from './import-dialog';
import { WorkflowCard } from './workflow-card';
import { useNodeKinds, useWorkflows, useWorkflowsStore } from './workflows-context';
import type { WorkflowsView } from './workflows-view';

export function WorkflowsList({ onOpen }: { onOpen: (view: WorkflowsView) => void }) {
  const store = useWorkflowsStore();
  const list = useWorkflows((state) => state.list);
  const toast = useToast();
  const [creating, setCreating] = useState(false);
  const [brought, setBrought] = useState<WorkflowView | null>(null);
  const { busy, run } = useAction();
  useNodeKinds(); // the look at an imported one needs their names
  useEffect(() => void store.load(), [store]);
  const all = list.status === 'ready' ? list.data : [];
  const own = all.filter(({ source, id }) => source !== 'builtin' && id !== brought?.graph?.id);
  const actions = (
    <div className="flex gap-2">
      <Button size="sm" icon={FileInput} loading={busy} onClick={() => void run(async () => setBrought(await store.import()))}>{t('flow.import')}</Button>
      <Button size="sm" variant="primary" icon={Plus} onClick={() => setCreating(true)}>{t('flow.create')}</Button>
    </div>
  );
  return (
    <PagePanel title={t('flow.title')} subtitle={t('flow.subtitle')} actions={actions}>
      {list.status === 'loading' && <Loading />}
      {list.status === 'failed' && <LoadFailed message={list.message} onRetry={() => void store.load()} />}
      {list.status === 'ready' && (
        <>
          {own.length > 0 && <Part title={t('flow.mine')} icon={UserRound} groups={[['', own]]} onOpen={onOpen} />}
          <Part title={t('flow.built_in')} icon={Box} groups={grouped(all.filter(({ source }) => source === 'builtin'))} onOpen={onOpen} />
          {own.length === 0 && <Empty icon={Workflow} title={t('flow.none')} text={t('flow.none_text')} action={<Button icon={Plus} onClick={() => setCreating(true)}>{t('flow.create')}</Button>} />}
        </>
      )}
      {creating && <CreateDialog list={all} onClose={() => setCreating(false)} onMade={(id, talk) => onOpen({ name: 'edit', id, talk })} />}
      {brought?.graph && (
        <ImportDialog
          view={brought}
          onKeep={() => { toast(t('flow.imported')); setBrought(null); }}
          onDrop={async () => { await store.remove(brought.graph?.id ?? ''); setBrought(null); }}
        />
      )}
    </PagePanel>
  );
}

/** The workflows by their group, in the order of the list. */
function grouped(list: Info[]) {
  const groups = new Map<string, Info[]>();
  for (const info of list) groups.set(info.group, [...(groups.get(info.group) ?? []), info]);
  return [...groups];
}

function Part({ title, icon: Icon, groups, onOpen }: { title: string; icon: LucideIcon; groups: [string, Info[]][]; onOpen: (view: WorkflowsView) => void }) {
  if (groups.length === 0) return null;
  return (
    <section aria-label={title} className="flex flex-col gap-3 not-last:mb-4">
      <h2 className="flex items-center gap-2 text-[17px] font-semibold"><Icon className="size-4 text-text-secondary" aria-hidden />{title}</h2>
      {groups.map(([group, list]) => (
        <div key={group} className="flex flex-col gap-2.5 not-last:mb-4">
          {group && <h3 className="text-[14.5px] font-semibold text-text-secondary">{group}</h3>}
          <ul aria-label={group || undefined} className="grid grid-cols-2 gap-4">{list.map((info) => <WorkflowCard key={info.id} info={info} onOpen={onOpen} />)}</ul>
        </div>
      ))}
    </section>
  );
}
