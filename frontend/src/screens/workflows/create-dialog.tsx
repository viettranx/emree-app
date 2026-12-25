import { ChevronRight, Sparkles } from 'lucide-react';
import { useState } from 'react';
import type { Info } from '../../api/localai/internal/flow';
import { Select } from '../../components/select';
import { Spinner } from '../../components/spinner';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import type { Said } from './editor/assist/assist-store';
import { NameDialog } from './name-dialog';
import { useWorkflowsStore } from './workflows-context';

type Props = { list: Info[]; onClose: () => void; /** `talk`: the assistant is to be open, with this conversation. */ onMade: (id: string, talk?: Said[]) => void };

/** A new workflow: from words, empty, or a copy of one that is there. */
export function CreateDialog({ list, onClose, onMade }: Props) {
  const store = useWorkflowsStore();
  const { busy, run } = useAction();
  const [from, setFrom] = useState('');
  const options = [{ value: '', label: t('flow.blank') }, ...list.map(({ id, name }) => ({ value: id, label: name }))];
  const make = async (name: string) => onMade(from ? await store.copy(from, name) : await store.create(name));
  const talk = () => void run(async () => onMade(await store.create(t('flow.new_name')), []));
  const words = (
    <>
      <button type="button" disabled={busy} onClick={talk} className={cn('flex w-full cursor-pointer items-center gap-3 rounded-xl border border-accent/40 bg-accent/8 px-3.5 py-3 text-left transition-colors hover:border-accent disabled:cursor-wait', FOCUS)}>
        <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-accent/12 text-accent"><Sparkles className="size-4" aria-hidden /></span>
        <span className="min-w-0 flex-1">
          <b className="block text-[13.5px] font-semibold text-text-primary">{t('assist.create')}</b>
          <span className="block text-[12.5px] leading-[18px]">{t('assist.create_text')}</span>
        </span>
        {busy ? <Spinner /> : <ChevronRight className="size-4 shrink-0" aria-hidden />}
      </button>
      <p className="flex items-center gap-3 text-[12px]"><span className="h-px flex-1 bg-border" />{t('assist.create_or')}<span className="h-px flex-1 bg-border" /></p>
    </>
  );
  return (
    <NameDialog title={t('flow.create_title')} start={t('flow.new_name')} confirm={t('flow.create_ok')} onClose={onClose} onDone={make} above={words}>
      <Select label={t('flow.start_from')} options={options} value={from} onChange={setFrom} />
    </NameDialog>
  );
}
