import { Copy, Download, Eye, FileInput, Pencil, Play, RefreshCw, RotateCcw, Sparkles, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { Menu, type MenuItem } from '../../components/menu';
import { Pill } from '../../components/pill';
import { StateIcon } from '../../components/state-icon';
import { useToast } from '../../components/toast';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { NameDialog } from '../workflows/name-dialog';
import { ReportPicture } from './pictures/report-picture';
import type { Card } from './report-api';
import { iconOf, lookOf } from './report-looks';
import { useReportsStore } from './reports-context';

/** One template: what its report looks like, what it answers, and what it needs. */
export function ReportCard({ card }: { card: Card }) {
  const { id, name, about, icon, area, needs, source, base, baseName, baseChanged, news } = card;
  const store = useReportsStore();
  const confirm = useConfirm();
  const toast = useToast();
  const { busy, run } = useAction();
  const [renaming, setRenaming] = useState(false);
  const builtIn = source === 'builtin';
  const Icon = iconOf(icon);
  const { ground, ink } = lookOf(area);
  const thing = { icon: Icon, title: name, detail: baseName ? t('report.from', { name: baseName }) : about };

  const see = (what: string) => void run(() => store.openSample(what));
  const save = () => void run(async () => {
    const file = await store.export(id);
    if (file) toast(t('report.exported', { name: file }));
  });
  const restore = async () => {
    if (await confirm({ title: t('report.restore_title'), text: t('report.restore_text'), thing, confirmLabel: t('report.restore_ok') })) void run(() => store.restore(id), t('report.restored'));
  };
  const takeNew = async () => {
    const yes = await confirm({ title: t('report.new_title', { name: baseName }), text: t('report.new_text', { name }), points: news.length ? { title: t('report.new_points'), lines: news } : undefined, confirmLabel: t('report.new_take') });
    if (yes) void run(() => store.restore(id), t('report.new_taken'));
  };
  const remove = async () => {
    if (await confirm({ title: t('report.delete_title'), text: t('report.delete_text'), thing, confirmLabel: t('report.delete_ok'), danger: true })) void run(() => store.remove(id), t('report.deleted'));
  };
  const items: MenuItem[] = builtIn
    ? [{ label: t('report.try'), icon: Eye, onSelect: () => see(id) }, { label: t('report.export'), icon: Download, onSelect: save }]
    : [
        ...(baseChanged ? [{ label: t('report.new_see'), icon: Eye, onSelect: () => see(base) }, { label: t('report.new_take'), icon: RefreshCw, onSelect: () => void takeNew() }] : []),
        { label: t('report.try'), icon: Eye, onSelect: () => see(id), separated: baseChanged },
        { label: t('flow.rename'), icon: Pencil, onSelect: () => setRenaming(true) },
        ...(base ? [{ label: t('report.restore'), icon: RotateCcw, onSelect: () => void restore() }] : []),
        { label: t('report.copy'), icon: Copy, onSelect: () => void run(() => store.copy(id), t('report.copied', { name })) },
        { label: t('report.export'), icon: Download, onSelect: save },
        { label: t('flow.delete'), icon: Trash2, onSelect: () => void remove(), separated: true },
      ];
  return (
    <li aria-label={name} aria-busy={busy || undefined} className="flex min-w-0 flex-col overflow-hidden rounded-[var(--radius-panel)] border border-border bg-surface-primary shadow-[var(--shadow-1)] transition-colors duration-150 hover:border-accent/60 dark:bg-surface-secondary">
      <div className={cn('p-3', ground)}><ReportPicture id={id} base={base} /></div>
      <div className="flex flex-1 flex-col gap-1.5 p-4 pt-3">
        <div className="flex items-start gap-2">
          <Icon className={cn('mt-1.5 size-5 shrink-0', ink)} aria-hidden />
          <h3 className="min-w-0 flex-1 pt-1 text-[15.5px] font-semibold leading-snug [overflow-wrap:anywhere]">{name}</h3>
          {baseChanged && <StateIcon icon={Sparkles} tone="info" label={t('report.new_tip')} />}
          <Menu size="sm" label={t('common.more', { name })} items={items} />
        </div>
        {about && <p className="line-clamp-3 text-[13px] leading-[1.5] text-text-secondary" title={about}>{about}</p>}
        {builtIn
          ? needs.length > 0 && <p className="text-[12.5px] leading-[1.5] text-text-muted">{t('report.needs')} <span className="font-medium text-text-secondary">{needs.join(', ')}</span></p>
          : baseName && <p className="text-[12.5px] leading-[1.5] text-text-muted">{t('report.from', { name: baseName })}</p>}
        {source === 'imported' && <span className="flex"><Pill icon={FileInput}>{t('flow.from_file')}</Pill></span>}
        <div className="mt-auto flex flex-wrap items-center gap-1.5 pt-2.5">
          <Button variant="primary" icon={Play} aria-label={t('report.use_name', { name })} onClick={() => store.use(card)}>{t('report.use')}</Button>
          {builtIn
            ? <Button variant="ghost" icon={Copy} disabled={busy} aria-label={t('report.copy_of', { name })} onClick={() => void run(() => store.copy(id), t('report.copied', { name }))}>{t('report.copy')}</Button>
            : <Button variant="ghost" icon={Pencil} disabled={busy} aria-label={t('report.edit_name', { name })} onClick={() => void run(() => store.edit(id))}>{t('report.edit')}</Button>}
        </div>
      </div>
      {renaming && <NameDialog title={t('flow.rename')} label={t('report.name')} start={name} confirm={t('flow.rename_ok')} onClose={() => setRenaming(false)} onDone={(next) => store.rename(id, next)} />}
    </li>
  );
}
