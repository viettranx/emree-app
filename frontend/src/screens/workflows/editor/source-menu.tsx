import { Cable } from 'lucide-react';
import { useRef, useState } from 'react';
import { MenuList } from '../../../components/menu';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { iconOf } from '../looks';
import { refusalOf } from '../wiring';
import { useEditorStore } from './editor-context';

/** Makes a wire without a mouse: a list of everything that fits into the port. */
export function SourceMenu({ node, port, onPick }: { node: string; port: string; onPick: (from: string, out: string) => void }) {
  const store = useEditorStore();
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const fitting = () =>
    Object.values(store.state.drawing.cards).flatMap((card) =>
      card.outputs.filter((out) => out.kind && !refusalOf(store.graph, store.manifests, { from: card.id, out: out.id, to: node, in: port }, store.state.plugs[node])).map((out) => ({ label: card.outputs.length > 1 ? `${card.title} · ${out.title || t('flow.port_error')}` : card.title, icon: iconOf(card.icon), onSelect: () => onPick(card.id, out.id) })),
    );
  const items = open ? unique(fitting()) : [];
  return (
    <>
      <button ref={trigger} type="button" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} className={cn('-ml-1.5 mt-1 inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-md px-1.5 text-[12.5px] font-medium text-accent-text hover:bg-surface-tertiary', FOCUS)}><Cable className="size-3.5" aria-hidden />{t('flow.choose_source')}</button>
      {open && items.length > 0 && <MenuList label={t('flow.choose_source')} trigger={trigger} items={items} onClose={(back) => { setOpen(false); if (back) trigger.current?.focus(); }} />}
      {open && items.length === 0 && <p role="status" className="text-caption text-text-muted">{t('flow.no_source')}</p>}
    </>
  );
}

/** Nodes may have the same name, but the lines of a menu may not. */
function unique<T extends { label: string }>(items: T[]): T[] {
  const seen = new Map<string, number>();
  return items.map((item) => {
    const n = (seen.get(item.label) ?? 0) + 1;
    seen.set(item.label, n);
    return n > 1 ? { ...item, label: `${item.label} (${n})` } : item;
  });
}
