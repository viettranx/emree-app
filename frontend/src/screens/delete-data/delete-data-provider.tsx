import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { DeleteReport, PrivacyService } from '../../api/localai/internal/api';
import { checkDataState, messageOf, unwrap } from '../../lib/call';
import { DeletedPage, DeletingPage } from './delete-pages';

type Stage = { at: 'deleting' } | { at: 'deleted'; report: DeleteReport };
/** Answers with the message to show when Go refused, or null. */
type DeleteAll = () => Promise<string | null>;

const Context = createContext<DeleteAll | null>(null);

/**
 * Deleting takes the whole window. The app stays mounted but hidden behind it,
 * so after a refusal the person is back exactly where they were.
 */
export function DeleteDataProvider({ children }: { children: ReactNode }) {
  const [stage, setStage] = useState<Stage | null>(null);
  const before = useRef<Element | null>(null);

  const deleteAll = useCallback<DeleteAll>(async () => {
    before.current = document.activeElement;
    setStage({ at: 'deleting' });
    try {
      setStage({ at: 'deleted', report: await unwrap(PrivacyService.DeleteAllData(), new DeleteReport()) });
      return null;
    } catch (error) {
      setStage(null);
      // A failure can also leave the data closed; only Go knows.
      checkDataState();
      return messageOf(error);
    }
  }, []);

  useEffect(() => {
    if (!stage && before.current instanceof HTMLElement) before.current.focus();
  }, [stage]);

  return (
    <Context value={deleteAll}>
      <div className={stage ? 'hidden' : 'contents'}>{children}</div>
      {stage?.at === 'deleting' && <DeletingPage />}
      {stage?.at === 'deleted' && <DeletedPage report={stage.report} />}
    </Context>
  );
}

export function useDeleteAllData(): DeleteAll {
  const deleteAll = useContext(Context);
  if (!deleteAll) throw new Error('useDeleteAllData needs a DeleteDataProvider');
  return deleteAll;
}
