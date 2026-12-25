import { CircleOff, Copy, Pencil, Play, Power, Split, Trash2, X } from 'lucide-react';
import { useState } from 'react';
import { Fold } from '../../../components/fold';
import { IconButton } from '../../../components/icon-button';
import { Menu } from '../../../components/menu';
import { useToast } from '../../../components/toast';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { manifestOf } from '../graph';
import { groupOf, iconOf } from '../looks';
import { NameDialog } from '../name-dialog';
import { isShown } from '../setting-values';
import { duplicate, setDisabled, setTitle } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';
import { InputTab } from './input-tab';
import { ResultTab } from './result-tab';
import { RunSettings } from './run-settings';
import { SettingField } from './setting-field';

type Tab = 'inputs' | 'settings' | 'result';
const TABS = [{ value: 'inputs', label: 'flow.tab_inputs' }, { value: 'settings', label: 'flow.tab_settings' }, { value: 'result', label: 'flow.tab_result' }] as const;

/** Everything about the chosen node: where its things come from, how it works, and what it gave. */
export function NodePanel({ id, onRun }: { id: string; onRun: (until: string) => void }) {
  const store = useEditorStore();
  const toast = useToast();
  const [tab, setTab] = useState<Tab>('settings');
  const [renaming, setRenaming] = useState(false);
  const node = useEditor((state) => state.history.now.nodes.find((one) => one.id === id));
  const card = useEditor((state) => state.drawing.cards[id]);
  const readOnly = useEditor((state) => state.readOnly);
  const problems = useEditor((state) => state.problems).filter((one) => one.node === id);
  if (!node || !card) return null;
  const manifest = manifestOf(node, store.manifests);
  const Icon = iconOf(card.icon);
  const copy = () => {
    const made = duplicate(store.graph, [id]);
    if (!made) return toast(t('flow.full'), 'err');
    store.edit(() => made.graph);
    store.select(made.ids);
  };
  const turn = (disabled: 'bypass' | 'off' | undefined) => store.edit((graph) => setDisabled(graph, id, disabled));
  const items = [
    { label: t('flow.rename'), icon: Pencil, onSelect: () => setRenaming(true) },
    { label: t('flow.duplicate'), icon: Copy, onSelect: copy },
    ...(node.disabled ? [{ label: t('flow.enable'), icon: Power, onSelect: () => turn(undefined) }] : [{ label: t('flow.bypass'), icon: Split, onSelect: () => turn('bypass') }, { label: t('flow.off'), icon: CircleOff, onSelect: () => turn('off') }]),
    { label: t('flow.node_delete'), icon: Trash2, onSelect: store.removeSelected, separated: true },
  ];
  return (
    <aside aria-label={card.title} className="flex w-[352px] shrink-0 flex-col border-l border-border">
      <div className="flex min-h-[62px] shrink-0 items-center gap-2.5 border-b border-border py-2 pl-3.5 pr-2">
        <span className={cn('grid size-8 shrink-0 place-items-center rounded-lg', groupOf(card.group).tile)}><Icon className="size-4" aria-hidden /></span>
        <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <h2 className="line-clamp-2 text-[14px] font-semibold leading-5" title={card.title}>{card.title}</h2>
          {manifest && manifest.title_vi !== card.title && <p className="truncate text-caption text-text-muted" title={manifest.title_vi}>{manifest.title_vi}</p>}
        </div>
        {!node.disabled && <IconButton size="sm" icon={Play} label={t('flow.run_to')} onClick={() => onRun(id)} />}
        {!readOnly && <Menu size="sm" label={t('common.more', { name: card.title })} items={items} />}
        <IconButton size="sm" icon={X} label={t('flow.close_panel')} onClick={() => store.select([])} />
      </div>
      <div role="tablist" aria-label={card.title} className="mx-3.5 mb-1.5 mt-3.5 grid shrink-0 grid-cols-3 gap-1 rounded-xl border border-border bg-surface-primary/60 p-1">
        {TABS.map(({ value, label }) => <button key={value} type="button" role="tab" aria-selected={tab === value} onClick={() => setTab(value)} className={cn('h-8 cursor-pointer rounded-lg text-[13px] font-medium text-text-secondary hover:text-text-primary aria-selected:bg-accent-fill aria-selected:text-on-accent', FOCUS)}>{t(label)}</button>)}
      </div>
      <div role="tabpanel" className="relative flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-3.5 pb-3.5 pt-2">
        {node.disabled && <p className="rounded-xl border border-border bg-surface-tertiary px-3 py-2 text-[13px] text-text-secondary">{t(node.disabled === 'off' ? 'flow.off_text' : 'flow.bypass_text')}</p>}
        {/* What is wrong with one setting stands beside that setting. */}
        {problems.filter((one) => tab !== 'settings' || !one.port || !manifest?.settings?.some(({ id: setting }) => setting === one.port)).map((one, i) => <p key={i} role="alert" className={cn('rounded-xl border px-3 py-2 text-[13px] [overflow-wrap:anywhere]', one.warning ? 'border-warning/45 bg-warning/10' : 'border-error/35 bg-error/10')}>{one.message_vi}</p>)}
        {!manifest && <p className="text-[13px] text-text-secondary">{t('flow.unknown_node')}</p>}
        {tab === 'inputs' && <InputTab key={id} card={card} />}
        {tab === 'result' && <ResultTab key={id} card={card} />}
        {tab === 'settings' && manifest && (
          <fieldset key={id} disabled={readOnly} className="flex min-w-0 flex-col gap-4">
            <Settings nodeId={id} advanced={false} />
            <Settings nodeId={id} advanced />
            {!manifest.can.form && !manifest.can.result && <RunSettings node={node} manifest={manifest} />}
          </fieldset>
        )}
      </div>
      {renaming && <NameDialog title={t('flow.rename_node')} start={card.title} confirm={t('flow.rename_ok')} onClose={() => setRenaming(false)} onDone={async (name) => store.edit((graph) => setTitle(graph, id, name))} />}
    </aside>
  );
}

/** The settings that count right now: the few most people need, or the rest behind "Nâng cao". */
function Settings({ nodeId, advanced }: { nodeId: string; advanced: boolean }) {
  const store = useEditorStore();
  const node = useEditor((state) => state.history.now.nodes.find((one) => one.id === nodeId));
  const wrong = useEditor((state) => state.problems).filter((one) => one.node === nodeId && !one.warning);
  const manifest = node && manifestOf(node, store.manifests);
  if (!node || !manifest) return null;
  const list = (manifest.settings ?? []).filter((setting) => !!setting.advanced === advanced && isShown(setting, manifest, node.params));
  if (list.length === 0) return advanced ? null : <p className="text-[13px] text-text-secondary">{t('flow.no_settings')}</p>;
  const fields = list.map((setting) => <SettingField key={setting.id} node={node} manifest={manifest} setting={setting} />);
  return advanced ? <Fold title={t('models.advanced')} needed={list.some(({ id }) => wrong.some((one) => one.port === id))}>{fields}</Fold> : fields;
}
