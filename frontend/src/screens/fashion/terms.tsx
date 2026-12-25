import { Check, FileText } from 'lucide-react';
import { FashionService } from '../../api/localai/internal/api';
import { Fold } from '../../components/fold';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useCall } from '../../lib/use-call';

const TERMS = [t('fashion.terms_1'), t('fashion.terms_2'), t('fashion.terms_3'), t('fashion.terms_4')];

/** What the maker of the model asks for, in short and in full. */
export function TermsText() {
  return (
    <>
      <Points lines={TERMS} />
      <div className="my-3"><Fold title={t('fashion.terms_full')} icon={FileText}><FullTerms /></Fold></div>
    </>
  );
}

export const Points = ({ lines }: { lines: string[] }) => (
  <ul className="flex flex-col gap-2 text-[13px]">
    {lines.map((line) => <li key={line} className="flex items-start gap-2.5"><Check className="mt-0.5 size-4 shrink-0 text-success" aria-hidden /><span className="min-w-0">{line}</span></li>)}
  </ul>
);

const readTerms = () => unwrap(FashionService.Terms(), '');

function FullTerms() {
  const { state } = useCall(readTerms);
  return <pre tabIndex={0} className="max-h-72 overflow-y-auto whitespace-pre-wrap font-sans text-caption text-text-secondary">{state.status === 'ready' ? state.data : state.status === 'failed' ? state.message : ''}</pre>;
}
