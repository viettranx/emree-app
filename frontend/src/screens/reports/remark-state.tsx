import { CircleAlert, Sparkles, Square } from 'lucide-react';
import { IconButton } from '../../components/icon-button';
import { Spinner } from '../../components/spinner';
import { StateIcon } from '../../components/state-icon';
import { t } from '../../lib/translate';
import { useReportsStore, useSession } from './reports-context';

/** Whether the words of the assistant are there. After a change they are hidden, and only this button writes new ones. */
export function RemarkState({ empty }: { empty: boolean }) {
  const { session } = useReportsStore();
  const remark = useSession((state) => state.remark);
  const outdated = useSession((state) => state.outdated);
  const why = useSession((state) => state.why);
  if (empty) return null;
  if (remark === 'writing') {
    return (
      <span role="status" className="inline-flex h-9 items-center gap-2 text-[13px] text-text-secondary">
        <Spinner />{t('report.writing')}
        <IconButton size="sm" icon={Square} label={t('report.stop_writing')} onClick={session.stop} />
      </span>
    );
  }
  if (remark === 'ready') return null;
  return (
    <>
      {remark === 'failed' && <StateIcon icon={CircleAlert} tone="bad" label={why} />}
      <IconButton icon={Sparkles} label={t(remark === 'failed' ? 'report.write_retry' : outdated ? 'report.write_again' : 'report.write')} className="text-accent!" onClick={() => void session.write()} />
    </>
  );
}
