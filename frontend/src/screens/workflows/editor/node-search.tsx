import { Search } from 'lucide-react';
import { useId, useState, type KeyboardEvent } from 'react';
import type { Manifest } from '../../../api/localai/internal/flow';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import type { Manifests } from '../graph';
import { GROUPS, groupOf, iconOf } from '../looks';

/** What most workflows need, on top while nothing is searched for. Those Go does not list are left out. */
const COMMON = ['in.file', 'in.text', 'doc.read', 'ai.ask', 'ai.extract', 'table.read', 'doc.write', 'out.show'];
/** The name of a dragged node kind. */
export const DRAG_TYPE = 'application/x-node-kind';

/** Without marks and in small letters, so that "dich" finds "Dịch". */
const plain = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/gi, 'd').toLowerCase();

export function findKinds(manifests: Manifests, wanted: string): Manifest[] {
  const words = plain(wanted).split(/\s+/).filter(Boolean);
  const rank = (one: Manifest) => (plain(one.title_vi).startsWith(words[0] ?? '') ? 0 : 1);
  return Object.values(manifests)
    .filter((one) => ((text) => words.every((word) => text.includes(word)))(plain([one.title_vi, one.about_vi, ...(one.words ?? [])].join(' '))))
    .sort((a, b) => rank(a) - rank(b));
}

type Props = {
  manifests: Manifests;
  /** Stands above the list. */
  label: string;
  onPick: (manifest: Manifest) => void;
  onEscape?: () => void;
  autoFocus?: boolean;
  draggable?: boolean;
};

/** Every kind of node, to be searched by name or by what it is for. Arrow keys and Enter work from the field. */
export function NodeSearch({ manifests, label, onPick, onEscape, autoFocus = false, draggable = false }: Props) {
  const [wanted, setWanted] = useState('');
  const [at, setAt] = useState(0);
  const list = useId();
  const all = Object.values(manifests);
  const searching = wanted.trim() !== '';
  const sections = searching
    ? [{ id: 'found', title: '', kinds: findKinds(manifests, wanted) }]
    : [
        { id: 'common', title: t('flow.often'), kinds: COMMON.flatMap((type) => manifests[type] ?? []) },
        ...GROUPS.map(({ id, title }) => ({ id, title: t(title), kinds: all.filter((one) => one.group === id) })),
        { id: 'other', title: t('flow.group_other'), kinds: all.filter((one) => !GROUPS.some(({ id }) => id === one.group)) },
      ].filter(({ kinds }) => kinds.length > 0);
  const flat = sections.flatMap(({ id, kinds }) => kinds.map((kind) => ({ key: `${id}:${kind.type}`, kind })));
  const current = flat[Math.min(at, flat.length - 1)];
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.nativeEvent.isComposing || event.keyCode === 229) return; // these keys belong to the input method
    if (event.key === 'Escape' && onEscape) onEscape();
    else if (event.key === 'ArrowDown') setAt(Math.min(at + 1, flat.length - 1));
    else if (event.key === 'ArrowUp') setAt(Math.max(at - 1, 0));
    else if (event.key === 'Enter' && current) onPick(current.kind);
    else return;
    event.preventDefault();
    event.stopPropagation();
    document.getElementById(`${list}-${Math.max(0, Math.min(flat.length - 1, at + (event.key === 'ArrowDown' ? 1 : -1)))}`)?.scrollIntoView({ block: 'nearest' });
  };
  let index = -1;
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <label className="relative m-2.5 mb-1.5 block shrink-0">
        <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-text-muted" aria-hidden />
        <input
          autoFocus={autoFocus}
          value={wanted}
          role="combobox"
          aria-expanded
          aria-controls={list}
          aria-activedescendant={searching && current ? `${list}-${flat.indexOf(current)}` : undefined}
          aria-label={label}
          placeholder={label}
          onChange={(event) => { setWanted(event.target.value); setAt(0); }}
          onKeyDown={onKeyDown}
          className={cn('h-9 w-full rounded-[var(--radius-control)] border border-border bg-surface-primary pl-9 pr-2 text-body placeholder:text-text-muted', FOCUS)}
        />
      </label>
      <div id={list} role="listbox" aria-label={label} className="min-h-0 flex-1 overflow-y-auto px-1.5 pb-2">
        {flat.length === 0 && <p className="px-2 py-3 text-[13px] text-text-secondary">{t('flow.no_nodes')}</p>}
        {sections.map(({ id, title, kinds }) => (
          <div key={id} role="group" aria-label={title || label}>
            {title && <h3 className="px-2 pb-1 pt-2.5 text-caption font-semibold text-text-secondary">{title}</h3>}
            {kinds.map((kind) => {
              index++;
              const Icon = iconOf(kind.icon);
              const chosen = flat[index] === current && (searching || autoFocus);
              return (
                <button
                  key={kind.type}
                  id={`${list}-${index}`}
                  type="button"
                  role="option"
                  aria-selected={chosen}
                  tabIndex={searching || autoFocus ? -1 : 0}
                  draggable={draggable}
                  onDragStart={(event) => event.dataTransfer.setData(DRAG_TYPE, kind.type)}
                  onClick={() => onPick(kind)}
                  data-tip={kind.about_vi}
                  className={cn('flex w-full cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5 text-left text-[13px] hover:bg-surface-tertiary', chosen && 'bg-surface-tertiary', FOCUS)}
                >
                  <span className={cn('grid size-6 shrink-0 place-items-center rounded-md', groupOf(kind.group).tile)}><Icon className="size-3.5" aria-hidden /></span>
                  <span className="min-w-0">{kind.title_vi}</span>
                </button>
              );
            })}
          </div>
        ))}
      </div>
    </div>
  );
}
