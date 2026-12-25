import { MessageSquareText, TriangleAlert } from 'lucide-react';
import { useRef } from 'react';
import type { WorkflowView } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { Dialog } from '../../components/dialog';
import { Note } from '../../components/note';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { manifestOf, readGraph, titleOf } from './graph';
import { groupOf, iconOf } from './looks';
import { readSegments, valueOf } from './setting-values';
import { useNodeKinds } from './workflows-context';

type Props = { view: WorkflowView; onKeep: () => void; onDrop: () => Promise<void> };

/** A workflow from somebody else is looked at first. Everything in it is only shown as text. */
export function ImportDialog({ view, onKeep, onDrop }: Props) {
  const keep = useRef<HTMLButtonElement>(null);
  const kinds = useNodeKinds();
  const { busy, run } = useAction();
  const manifests = kinds.status === 'ready' ? kinds.data : {};
  const { name, about, nodes } = readGraph(view.graph);
  const drop = () => void run(onDrop);
  const prompts = nodes.flatMap((node) => {
    const manifest = manifestOf(node, manifests);
    if (!manifest?.can.role) return [];
    const words = (manifest.settings ?? []).filter(({ control }) => control === 'prompt').map((setting) => readSegments(valueOf(setting, node.params)).map((one) => one.text ?? `[${one.label ?? one.field ?? '…'}]`).join('')).join('\n').trim();
    return words ? [{ id: node.id, title: titleOf(node, manifests), words }] : [];
  });
  const problems = (view.problems ?? []).filter((one) => !one.warning);
  return (
    <Dialog
      wide
      title={t('flow.import_title')}
      text={t('flow.import_text')}
      first={keep}
      onClose={drop}
      footer={<><Button loading={busy} onClick={drop}>{t('flow.import_no')}</Button><Button ref={keep} variant="primary" disabled={busy} onClick={onKeep}>{t('flow.import_yes')}</Button></>}
    >
      <div className="flex flex-col gap-3.5 text-text-primary [overflow-wrap:anywhere]">
        <div><b className="block text-[15px] font-semibold">{name}</b>{about && <p className="text-[13px] text-text-secondary">{about}</p>}</div>
        <section>
          <h3 className="mb-1.5 text-[13px] font-medium text-text-secondary">{t('flow.import_steps', { n: String(nodes.length) })}</h3>
          <ul className="flex flex-wrap gap-1.5">
            {nodes.map((node) => {
              const manifest = manifestOf(node, manifests);
              const Icon = iconOf(manifest?.icon);
              return (
                <li key={node.id} className="inline-flex max-w-full items-center gap-1.5 rounded-lg border border-border bg-surface-primary py-1 pl-1 pr-2.5 text-[12.5px]">
                  <span className={cn('grid size-6 shrink-0 place-items-center rounded-md', groupOf(manifest?.group).tile)}><Icon className="size-3.5" aria-hidden /></span>
                  {titleOf(node, manifests)}
                </li>
              );
            })}
          </ul>
        </section>
        {prompts.length > 0 && (
          <section className="flex flex-col gap-2">
            <h3 className="flex items-center gap-1.5 text-[13px] font-medium text-text-secondary"><MessageSquareText className="size-3.5" aria-hidden />{t('flow.import_prompts')}</h3>
            {prompts.map(({ id, title, words }) => (
              <div key={id} className="rounded-xl border border-border bg-surface-primary px-3 py-2.5 text-[13px]"><b className="block font-semibold">{title}</b><p className="whitespace-pre-wrap text-text-secondary">{words}</p></div>
            ))}
          </section>
        )}
        {problems.length > 0 && <Note tone="warn" icon={TriangleAlert} title={t('flow.import_problems')}>{problems.slice(0, 5).map((one, i) => <span key={i} className="block">{one.message_vi}</span>)}</Note>}
        <p className="text-caption text-text-secondary">{t('flow.import_safe')}</p>
      </div>
    </Dialog>
  );
}
