import { Copy, Download, FileInput, Hand, History, Pencil, Play, RotateCcw, Trash2 } from 'lucide-react';
import { useState, type MouseEvent } from 'react';
import { WorkflowService } from '../../api/localai/internal/api';
import type { Info } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { Menu, type MenuItem } from '../../components/menu';
import { Pill } from '../../components/pill';
import { Spinner } from '../../components/spinner';
import { useToast } from '../../components/toast';
import { unwrap } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { iconOf } from './looks';
import { NeedPill, needsOf, useMissingNeeds } from './picture-needs';
import { NameDialog } from './name-dialog';
import { isActive } from './run-states';
import { useNodeKinds, useWorkflows, useWorkflowsStore } from './workflows-context';
import { inkOf, WorkflowPicture } from './workflow-picture';
import type { WorkflowsView } from './workflows-view';

export function WorkflowCard({ info, onOpen }: { info: Info; onOpen: (view: WorkflowsView) => void }) {
  const { id, name, about, icon, nodes, source, base } = info;
  const store = useWorkflowsStore();
  const confirm = useConfirm();
  const toast = useToast();
  const { busy, run } = useAction();
  const [renaming, setRenaming] = useState(false);
  const working = useWorkflows((state) => state.runs[id]?.find((one) => isActive(one.state)));
  const kinds = useNodeKinds();
  const [missing] = useMissingNeeds(kinds.status === 'ready' ? needsOf(info.types ?? [], kinds.data) : []);
  const builtIn = source === 'builtin';
  const Icon = iconOf(icon);

  const copy = () => void run(async () => void (await store.copy(id, t('flow.copy_name', { name }))), t('flow.copied'));
  const save = () =>
    void run(async () => {
      const file = await unwrap(WorkflowService.Export(id), '');
      if (file) toast(t('flow.exported', { name: file }));
    });
  const remove = async () => {
    const yes = await confirm({ title: t('flow.delete_title'), text: t('flow.delete_text'), thing: { icon: iconOf(icon), title: name, detail: about || t('flow.count', { n: String(nodes) }) }, confirmLabel: t('flow.delete'), danger: true });
    if (yes) void run(() => store.remove(id), t('flow.deleted'));
  };
  const restore = async () => {
    const original = store.state.list.status === 'ready' ? store.state.list.data.find((one) => one.id === base)?.name : undefined;
    const yes = await confirm({ title: t('flow.restore_title'), text: t('flow.restore_text'), thing: { icon: iconOf(icon), title: name, detail: original ? t('flow.restore_from', { name: original }) : undefined }, confirmLabel: t('flow.restore_ok') });
    if (yes) void run(() => store.restore(id), t('flow.restored'));
  };
  const items: MenuItem[] = [
    { label: t('flow.copy'), icon: Copy, onSelect: copy },
    { label: t('flow.export'), icon: Download, onSelect: save },
    { label: t('flow.runs'), icon: History, onSelect: () => onOpen({ name: 'use', id }) },
    ...(builtIn ? [] : [
      { label: t('flow.rename'), icon: Pencil, onSelect: () => setRenaming(true) },
      ...(base ? [{ label: t('flow.restore'), icon: RotateCcw, onSelect: () => void restore() }] : []),
      { label: t('flow.delete'), icon: Trash2, onSelect: () => void remove(), separated: true },
    ]),
  ];
  const open = () => onOpen({ name: 'edit', id });
  // The buttons, and the menu and dialogs that belong to the card, do their own work.
  const press = ({ target, currentTarget }: MouseEvent<HTMLElement>) => {
    if (target instanceof Element && currentTarget.contains(target) && !target.closest('button, dialog, [role="dialog"], [role="menu"]')) open();
  };
  return (
    <li onClick={press} aria-label={name} aria-busy={busy || undefined} className="flex min-w-0 cursor-pointer flex-col overflow-hidden rounded-[var(--radius-panel)] border border-border bg-surface-primary shadow-[var(--shadow-1)] transition-colors duration-150 hover:border-accent/60 dark:bg-surface-secondary">
      <WorkflowPicture info={info} />
      <div className="flex flex-1 flex-col gap-1 p-4 pt-3.5">
        <div className="flex items-start gap-2">
          <Icon className={cn('mt-1 size-5 shrink-0', inkOf(info))} aria-hidden />
          <h4 className="min-w-0 flex-1 pt-0.5 text-[16px] font-semibold leading-6 [overflow-wrap:anywhere]"><button type="button" className={cn('cursor-pointer rounded text-left', FOCUS)} onClick={open}>{name}</button></h4>
          <Menu size="sm" label={t('common.more', { name })} items={items} />
        </div>
        {about && <p className="line-clamp-3 text-pretty text-[13.5px] leading-5 text-text-secondary" title={about}>{about}</p>}
        {(source === 'imported' || working || missing) && (
          <span className="flex flex-wrap gap-1.5 pt-1.5">
            {source === 'imported' && <Pill icon={FileInput}>{t('flow.from_file')}</Pill>}
            {missing && <NeedPill need={missing} />}
            {working && (working.state === 'waiting_confirm' ? <Pill tone="slow" icon={Hand}>{t('flow.waits')}</Pill> : <Pill tone="info"><span className="inline-flex items-center gap-1"><Spinner />{t('flow.running')}</span></Pill>)}
          </span>
        )}
        <div className="mt-auto flex flex-wrap items-center gap-2 pt-3">
          <Button variant="primary" icon={Play} aria-label={t('flow.use_name', { name })} onClick={() => onOpen({ name: 'use', id, run: working?.id })}>{t(working ? 'flow.see_run' : 'flow.start')}</Button>
          <Button variant="ghost" aria-label={t('flow.edit_name', { name })} onClick={open}>{t(builtIn ? 'flow.look_steps' : 'flow.edit_steps')}</Button>
        </div>
      </div>
      {renaming && <NameDialog title={t('flow.rename')} start={name} confirm={t('flow.rename_ok')} onClose={() => setRenaming(false)} onDone={(next) => store.rename(id, next)} />}
    </li>
  );
}
