import { Minus, Pencil, Plus } from 'lucide-react';
import { useState } from 'react';
import type { Change, Difference } from '../../../../api/localai/internal/flow/assist';
import { cn, FOCUS } from '../../../../lib/class-names';
import { t } from '../../../../lib/translate';
import { useModels } from '../../../models/models-context';
import { manifestOf, type GraphNode } from '../../graph';
import { tellMark } from '../draft-badge';
import { useEditorStore } from '../editor-context';
import { shownGraph } from '../editor-store';
import type { Mark } from '../preview';
import { useSeeNode } from '../see-node';
import { tellSetting } from './tell-setting';

const LOOK = { add: [Plus, 'bg-success/15 text-success'], change: [Pencil, 'bg-warning/15 text-warning'], remove: [Minus, 'bg-error/15 text-error'] } as const;
/** What is shown before somebody asks for more: settings of a node, letters of a value. */
const FEW = 3;
const LETTERS = 90;
const MORE = cn('cursor-pointer rounded font-medium text-accent-text hover:underline', FOCUS);

const markOf = (kind: string): Mark => (kind === 'add' || kind === 'remove' ? kind : 'change');

type Told = { name: string; before: string | null; after: string };
type Props = { change: Change; /** As it is in the draft. */ node: GraphNode | undefined; /** Only the name. */ brief: boolean };

/** One change of a draft. A press moves the canvas to it. */
export function ChangeRow({ change, node, brief }: Props) {
  const see = useSeeNode();
  const store = useEditorStore();
  const modelName = useModels(({ view }) => (view.status === 'ready' ? view.data.models : undefined));
  const [all, setAll] = useState(false);
  const mark = markOf(change.kind);
  const [Icon, tone] = LOOK[mark];
  const manifest = node && manifestOf(node, store.manifests);
  const whole = change.kind === 'rename';
  const settingOf = ({ setting, title_vi: title }: Difference) => manifest?.settings?.find((one) => one.id === setting && one.title_vi === title);
  // A setting can have the id "title" as well, so what Go calls it decides.
  const isName = (one: Difference) => one.setting === 'title' && !settingOf(one);
  const tell = (one: Difference, value: unknown) => isName(one) ? (typeof value === 'string' && value) || (manifest?.title_vi ?? '') : tellSetting(settingOf(one), value, (id) => modelName?.find((one) => one.id === id)?.name ?? t('flow.model_gone'));
  const lines = (brief || mark === 'remove' ? [] : change.settings).flatMap((one): Told[] => {
    const name = isName(one) ? t(whole ? 'flow.name' : 'assist.node_name') : one.title_vi || one.setting;
    const after = tell(one, one.after);
    // The badge says already that all of it is new, and the name stands above.
    if (mark === 'add') return after && !isName(one) ? [{ name, before: null, after }] : [];
    return [{ name, before: tell(one, one.before), after }];
  });
  const shown = all ? lines : lines.slice(0, FEW);
  const kind = !brief && mark === 'add' && manifest && manifest.title_vi !== change.name ? manifest.title_vi : '';
  const there = !whole && shownGraph(store.state).nodes.some(({ id }) => id === change.node);
  return (
    <li className="px-0.5">
      <button type="button" disabled={!there} onClick={() => see(change.node)} className={cn('flex w-full items-start gap-2.5 rounded-lg px-1.5 py-1.5 text-left enabled:cursor-pointer enabled:hover:bg-surface-tertiary', FOCUS)}>
        <span role="img" aria-label={tellMark(mark)} data-tip={tellMark(mark)} className={cn('mt-px grid size-5 shrink-0 place-items-center rounded-md', tone)}><Icon className="size-3" aria-hidden /></span>
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <b className="block text-[13px] font-medium leading-5">{whole ? t('assist.renamed', { name: change.name }) : change.name}</b>
          {kind && <span className="block text-[12px] leading-[18px] text-text-secondary">{kind}</span>}
        </span>
      </button>
      {(shown.length > 0 || (change.wired && !brief)) && (
        <div className="flex flex-col gap-1 pb-1.5 pl-9 pr-1.5 text-[12px] leading-[18px] text-text-secondary [overflow-wrap:anywhere]">
          {change.wired && <p>{t('assist.wired')}</p>}
          {shown.map((line, i) => <Line key={i} {...line} />)}
          {lines.length > FEW && !all && <button type="button" onClick={() => setAll(true)} className={cn(MORE, 'self-start')}>{t('flow.see_more', { n: String(lines.length - FEW) })}</button>}
        </div>
      )}
    </li>
  );
}

const cut = (text: string) => (text.length > LETTERS ? `${text.slice(0, LETTERS).trimEnd()}…` : text);

function Line({ name, before, after }: Told) {
  const [whole, setWhole] = useState(false);
  const long = (before?.length ?? 0) > LETTERS || after.length > LETTERS;
  const say = (text: string) => (text ? (whole ? text : cut(text)) : t('assist.empty'));
  return (
    <div>
      <p className={cn(whole && 'max-h-64 overflow-y-auto whitespace-pre-wrap')} tabIndex={whole ? 0 : undefined}>
        <span>{name}: </span>
        {before === after ? <span className="text-text-primary">{t('assist.differs')}</span> : (
          <>
            {before !== null && <><del className="text-text-muted">{say(before)}</del> <span role="img" aria-label={t('assist.becomes')}>→</span> </>}
            <span className="text-text-primary">{say(after)}</span>
          </>
        )}
      </p>
      {long && <button type="button" aria-expanded={whole} onClick={() => setWhole(!whole)} className={MORE}>{t(whole ? 'assist.less' : 'assist.whole')}</button>}
    </div>
  );
}
