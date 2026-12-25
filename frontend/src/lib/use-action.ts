import { useState } from 'react';
import { useToast } from '../components/toast';
import { messageOf } from './call';

/** Runs one action at a time for a button, and says why when Go refuses. Answers whether it worked. */
export function useAction() {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const run = async (action: () => Promise<void>, done?: string): Promise<boolean> => {
    setBusy(true);
    try {
      await action();
      if (done) toast(done);
      return true;
    } catch (error) {
      toast(messageOf(error), 'err');
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { busy, run };
}
