import { CircleOff, Copy, Group as GroupIcon, Pencil, Power, Split, Trash2, Ungroup, X } from 'lucide-react';
import { useState } from 'react';
import { Button } from '../../../components/button';
import { IconButton } from '../../../components/icon-button';
import { useToast } from '../../../components/toast';
import { t } from '../../../lib/translate';
import { NameDialog } from '../name-dialog';
import { addGroup, duplicate, editGroup, setDisabled } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';

/** What can be done with several nodes at once. */
export function SelectionPanel({ ids }: { ids: string[] }) {
  const store = useEditorStore();
  const toast = useToast();
  const readOnly = useEditor((state) => state.readOnly);
  const groups = useEditor((state) => state.history.now.groups) ?? [];
  const nodes = useEditor((state) => state.history.now.nodes);
  const [naming, setNaming] = useState(false);
  // The whole of a group is chosen when its name was pressed.
  const at = groups.findIndex((group) => group.nodes.length === ids.length && group.nodes.every((id) => ids.includes(id)));
  const off = nodes.some((node) => ids.includes(node.id) && node.disabled);
  const turn = (disabled: 'bypass' | 'off' | undefined) => store.edit((graph) => ids.reduce((next, id) => setDisabled(next, id, disabled), graph));
  const copy = () => {
    const made = duplicate(store.graph, ids);
    if (!made) return toast(t('flow.full'), 'err');
    store.edit(() => made.graph);
    store.select(made.ids);
  };
  const name = async (title: string) => store.edit((graph) => (at < 0 ? addGroup(graph, title, ids) : editGroup(graph, at, (group) => ({ ...group, title }))));
  return (
    <aside aria-label={t('flow.chosen', { n: String(ids.length) })} className="flex w-[240px] shrink-0 flex-col gap-2 border-l border-border p-3.5">
      <div className="mb-1 flex items-center gap-2"><h2 className="min-w-0 flex-1 text-[14px] font-semibold">{at < 0 ? t('flow.chosen', { n: String(ids.length) }) : groups[at]?.title || t('flow.group')}</h2><IconButton size="sm" icon={X} label={t('flow.close_panel')} onClick={() => store.select([])} /></div>
      {!readOnly && (
        <>
          {at < 0 ? <Button icon={GroupIcon} onClick={() => setNaming(true)}>{t('flow.make_group')}</Button> : (
            <>
              <Button icon={Pencil} onClick={() => setNaming(true)}>{t('flow.rename_group')}</Button>
              <Button icon={Ungroup} onClick={() => store.edit((graph) => editGroup(graph, at, () => null))}>{t('flow.ungroup')}</Button>
            </>
          )}
          <Button icon={Copy} onClick={copy}>{t('flow.duplicate')}</Button>
          {off ? <Button icon={Power} onClick={() => turn(undefined)}>{t('flow.enable_all')}</Button> : <><Button icon={Split} onClick={() => turn('bypass')}>{t('flow.bypass_all')}</Button><Button icon={CircleOff} onClick={() => turn('off')}>{t('flow.off_all')}</Button></>}
          <Button variant="danger" icon={Trash2} onClick={store.removeSelected}>{t('flow.nodes_delete')}</Button>
        </>
      )}
      {naming && <NameDialog title={t(at < 0 ? 'flow.make_group' : 'flow.rename_group')} label={t('flow.group_name')} start={at < 0 ? t('flow.group') : (groups[at]?.title ?? '')} confirm={t('flow.rename_ok')} onClose={() => setNaming(false)} onDone={name} />}
    </aside>
  );
}
