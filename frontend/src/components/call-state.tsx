import { TriangleAlert } from 'lucide-react';
import { t } from '../lib/translate';
import { Button } from './button';
import { Note } from './note';

/** What stands in for content while it loads. */
export function Loading() {
  return (
    <div role="status" aria-label={t('common.loading')} className="h-24 animate-pulse rounded-[var(--radius-panel)] bg-text-muted/20" />
  );
}

/** What stands in for content that could not be loaded. */
export function LoadFailed({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <Note tone="err" icon={TriangleAlert} action={<Button size="sm" onClick={onRetry}>{t('common.retry')}</Button>}>
      {message}
    </Note>
  );
}
