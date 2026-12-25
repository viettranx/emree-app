/** How far a piece of work is, 0 to 100. A null value says that it runs without saying how far it is. */
export function ProgressBar({ label, percent, resting = false }: { label: string; percent: number | null; resting?: boolean }) {
  return (
    <div role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent ?? undefined} className="h-1.5 min-w-10 overflow-hidden rounded-full bg-text-muted/20">
      {percent === null ? (
        <div className="h-full w-1/3 animate-indeterminate rounded-full bg-accent" />
      ) : (
        <div className={`h-full rounded-full transition-[width] duration-200 ${resting ? 'bg-warning' : 'bg-accent'}`} style={{ width: `${percent}%` }} />
      )}
    </div>
  );
}
