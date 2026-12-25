import { useCallback, useEffect, useState } from 'react';
import { DriverService } from '../../api/localai/internal/api';
import { State, Status } from '../../api/localai/internal/driver';
import { useConfirm } from '../../components/confirm-dialog';
import { messageOf, unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useToast } from '../../components/toast';

/** The driver of an NVIDIA card. waiting: there is such a card and it cannot be used. */
export function useDriver(waiting: boolean) {
  const confirm = useConfirm();
  const toast = useToast();
  const [status, setStatus] = useState(new Status());
  const look = useCallback(() => unwrap(DriverService.Status(waiting), new Status()).then(setStatus, () => {}), [waiting]);
  useEffect(() => {
    if (waiting) void look();
  }, [waiting, look]);

  const install = async () => {
    const lines = [t('parts.driver_point_password'), t('parts.driver_point_net'), t('parts.driver_point_restart')];
    if (!(await confirm({ title: t('parts.driver_ask'), text: t('parts.driver_ask_text'), confirmLabel: t('parts.driver_install'), points: { title: t('parts.driver_points'), lines } }))) return;
    setStatus((old) => new Status({ ...old, state: State.Installing }));
    await unwrap(DriverService.Install(), false).catch(() => {}); // the status says how it ended
    await look();
  };
  const restart = async () => {
    if (!(await confirm({ title: t('parts.restart_ask'), text: t('parts.restart_ask_text'), confirmLabel: t('parts.restart_ok') }))) return;
    await unwrap(DriverService.Reboot(), false).catch((error: unknown) => toast(messageOf(error), 'err'));
  };
  return { ...status, look, install, restart };
}

export type Driver = ReturnType<typeof useDriver>;
