import type { ReactNode } from 'react';
import type { Change } from '../../../../api/localai/internal/flow/assist';
import type { Graph } from '../../graph';
import { ChangeRow } from './change-row';

type Props = { title: string; changes: Change[]; graph: Graph; brief?: boolean; /** What can be done with them. */ children?: ReactNode };

/** The changes of a draft, as code found them. */
export function ChangeCard({ title, changes, graph, brief = false, children }: Props) {
  return (
    <section aria-label={title} className="rounded-xl border border-accent/35 bg-surface-primary p-1.5 shadow-sm dark:bg-surface-secondary">
      <h3 className="px-2 pb-1 pt-1.5 text-[13px] font-semibold">{title}</h3>
      <ul>{changes.map((change) => <ChangeRow key={change.node} change={change} node={graph.nodes.find(({ id }) => id === change.node)} brief={brief} />)}</ul>
      {children && <div className="mt-1.5 flex flex-wrap items-center justify-end gap-2 border-t border-border px-1 pb-0.5 pt-2">{children}</div>}
    </section>
  );
}
