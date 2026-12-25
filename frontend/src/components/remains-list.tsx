import { t } from '../lib/translate';

/** What a deletion left behind. */
export function RemainsList({ failed, kept }: { failed: string[]; kept: string[] }) {
  if (failed.length + kept.length === 0) return null;
  return (
    <div className="rounded-xl border border-border bg-surface-primary px-3.5 pb-3 pt-1.5 text-[13px] text-text-primary [overflow-wrap:anywhere]">
      <Names title={t('remains.failed')} names={failed} />
      <Names title={t('remains.kept')} names={kept} />
    </div>
  );
}

function Names({ title, names }: { title: string; names: string[] }) {
  if (names.length === 0) return null;
  return (
    <div className="mt-1.5">
      <p className="text-text-secondary">{title}</p>
      <ul className="list-disc pl-5">
        {names.map((name) => <li key={name}>{name}</li>)}
      </ul>
    </div>
  );
}
