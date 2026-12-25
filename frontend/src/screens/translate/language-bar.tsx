import { ArrowLeftRight, ArrowRight } from 'lucide-react';
import { IconButton } from '../../components/icon-button';
import { Select } from '../../components/select';
import { t } from '../../lib/translate';
import { LANGUAGES, withSource, withTarget } from './languages';
import { useChoices } from './translate-context';

const SOURCES = [{ value: '', label: t('language.auto') }, ...LANGUAGES];

export function LanguageBar() {
  const { languages, setLanguages } = useChoices();
  const { source, target } = languages;
  return (
    <div className="flex items-end gap-2">
      <Select label={t('translate.from')} options={SOURCES} value={source} onChange={(next) => setLanguages(withSource(languages, next))} />
      {source ? (
        <IconButton icon={ArrowLeftRight} label={t('translate.swap')} onClick={() => setLanguages({ source: target, target: source })} />
      ) : (
        <span className="grid size-9 shrink-0 place-items-center text-text-muted"><ArrowRight className="size-4" aria-hidden /></span>
      )}
      <Select label={t('translate.to')} options={LANGUAGES} value={target} onChange={(next) => setLanguages(withTarget(languages, next))} />
    </div>
  );
}
