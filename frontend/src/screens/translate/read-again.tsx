import { Eye } from 'lucide-react';
import { t } from '../../lib/translate';

/** No check can notice that two parties or two numbers changed places, so the person has to look. */
export function ReadAgain() {
  return (
    <p className="flex items-start justify-center gap-1.5 text-caption text-text-secondary">
      <Eye className="mt-0.5 size-3.5 shrink-0" aria-hidden />
      {t('translate.read_again')}
    </p>
  );
}
