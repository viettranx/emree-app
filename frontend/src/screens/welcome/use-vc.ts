import { useCallback, useEffect, useState } from 'react';
import { VCService } from '../../api/localai/internal/api';
import { Status } from '../../api/localai/internal/vcruntime';
import { messageOf, unwrap } from '../../lib/call';
import { useAppEvent } from '../../lib/use-app-event';

/** The Visual C++ libraries of Windows, without which no engine runs. missing is never true on other systems. */
export function useVC(onDone: () => void) {
  const [status, setStatus] = useState(new Status());
  const [why, setWhy] = useState('');
  useAppEvent('vc.state', setStatus);
  const look = useCallback(() => unwrap(VCService.Status(), new Status()).then(setStatus, () => {}), []);
  useEffect(() => void look(), [look]);
  const install = async () => {
    setWhy('');
    await unwrap(VCService.Install(), false).catch((error: unknown) => setWhy(messageOf(error)));
    await look();
    onDone();
  };
  return { ...status, why, look, install };
}

export type VC = ReturnType<typeof useVC>;
