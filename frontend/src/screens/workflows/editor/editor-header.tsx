import { Check, CircleAlert, Download, FolderPlus, Info, Pencil, Play, Redo2, Sparkles, Undo2 } from 'lucide-react';
import { useState, type ReactNode, type RefObject } from 'react';
import { WorkflowService } from '../../../api/localai/internal/api';
import { Button } from '../../../components/button';
import { useConfirm } from '../../../components/confirm-dialog';
import { IconButton } from '../../../components/icon-button';
import { Menu } from '../../../components/menu';
import { Spinner } from '../../../components/spinner';
import { StateIcon } from '../../../components/state-icon';
import { useToast } from '../../../components/toast';
import { PageHeader } from '../../../layout/page-panel';
import { unwrap } from '../../../lib/call';
import { t } from '../../../lib/translate';
import { useAction } from '../../../lib/use-action';
import { NameDialog } from '../name-dialog';
import { useWorkflowsStore } from '../workflows-context';
import type { WorkflowsView } from '../workflows-view';
import { AboutDialog } from './about-dialog';
import { useAssist, useAssistStore } from './assist/assist-context';
import { useEditor, useEditorStore } from './editor-context';
import { isFixed } from './editor-store';

type Props = { /** The button that opens the assistant. */ toggle: RefObject<HTMLButtonElement | null>; tabs: ReactNode; onBack: () => void; onRun: () => void; /** What could not be stored needs an answer. */ onResolve: () => void; onOpen: (view: WorkflowsView) => void };

export function EditorHeader({ toggle, tabs, onBack, onRun, onResolve, onOpen }: Props) {
  const store = useEditorStore();
  const workflows = useWorkflowsStore();
  const toast = useToast();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const [dialog, setDialog] = useState<'name' | 'about' | null>(null);
  const name = useEditor((state) => state.history.now.name);
  const undo = useEditor((state) => state.history.past.length > 0);
  const redo = useEditor((state) => state.history.future.length > 0);
  const readOnly = useEditor((state) => state.readOnly);
  const locked = useEditor((state) => state.locked);
  const fixed = useEditor(isFixed);
  const assist = useAssistStore();
  const assisting = useAssist((state) => state.open);
  const { id } = store.graph;
  const save = () =>
    void run(async () => {
      if (!(await store.flush())) return onResolve();
      const yes = await confirm({ title: t('flow.export_title'), text: t('flow.export_text'), confirmLabel: t('flow.export_ok') });
      const file = yes && (await unwrap(WorkflowService.Export(id), ''));
      if (file) toast(t('flow.exported', { name: file }));
    });
  const copy = () => void run(async () => { if (await store.flush()) onOpen({ name: 'edit', id: await workflows.copy(id, t('flow.copy_name', { name })) }); }, t('flow.copied'));
  const items = [
    ...(fixed ? [] : [{ label: t('flow.rename'), icon: Pencil, onSelect: () => setDialog('name') }, { label: t('flow.about'), icon: Info, onSelect: () => setDialog('about') }]),
    { label: t('flow.copy'), icon: FolderPlus, onSelect: copy },
    { label: t('flow.export'), icon: Download, onSelect: save },
  ];
  return (
    <>
      <PageHeader
        title={name}
        onBack={onBack}
        focusTitle
        actions={
          <>
            <Button ref={toggle} icon={Sparkles} aria-label={t('assist.title')} aria-pressed={assisting} className="aria-pressed:border-accent aria-pressed:bg-accent/12 aria-pressed:text-accent-text" onClick={() => assist.setOpen(!assisting)}>{t('assist.open')}</Button>
            {!readOnly && <SaveMark onResolve={onResolve} />}
            {!readOnly && <IconButton icon={Undo2} label={t('flow.undo')} disabled={!undo || locked} onClick={store.undo} />}
            {!readOnly && <IconButton icon={Redo2} label={t('flow.redo')} disabled={!redo || locked} onClick={store.redo} />}
            {tabs}
            <Button variant="primary" icon={Play} disabled={locked} onClick={onRun}>{t('flow.run')}</Button>
            <Menu label={t('common.more', { name })} items={items} />
          </>
        }
      />
      <span className="sr-only" aria-live="polite">{busy ? t('common.loading') : ''}</span>
      {dialog === 'name' && <NameDialog title={t('flow.rename')} start={name} confirm={t('flow.rename_ok')} onClose={() => setDialog(null)} onDone={async (next) => store.edit((graph) => ({ ...graph, name: next }))} />}
      {dialog === 'about' && <AboutDialog onClose={() => setDialog(null)} />}
    </>
  );
}

function SaveMark({ onResolve }: { onResolve: () => void }) {
  const saving = useEditor((state) => state.saving);
  const refused = useEditor((state) => state.refused);
  if (saving === 'saved') return <StateIcon icon={Check} tone="ready" label={t('flow.saved')} />;
  if (saving === 'failed' || saving === 'conflict') return <Button size="sm" variant="danger" icon={CircleAlert} data-tip={refused} onClick={onResolve}>{t('flow.not_saved')}</Button>;
  return <span role="img" aria-label={t('flow.saving')} data-tip={t('flow.saving')} className="grid size-7 place-items-center text-text-muted"><Spinner /></span>;
}
