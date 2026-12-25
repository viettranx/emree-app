import { State } from '../../api/localai/internal/driver';
import { Status } from '../../api/localai/internal/fit';
import type { Model, View } from '../../api/localai/internal/models';
import { State as VCState } from '../../api/localai/internal/vcruntime';
import { t } from '../../lib/translate';
import { MachineCard } from '../models/machine-card';
import { FastOffer } from './fast-offer';
import { MachineParts, PartsLooking } from './machine-parts';
import type { Starters } from './starters';
import { StepHead } from './step-head';
import type { Driver } from './use-driver';
import type { VC } from './use-vc';

type Props = { view: View; starters: Starters; driver: Driver; vc: VC; checking: boolean; onCheck: () => void; fast: Model | undefined; fastOn: boolean; onFast: (on: boolean) => void };

/** The words above the machine: the first thing that is wrong, or how well it will run. */
function headOf({ machine, engine_ready }: View, { best }: Starters, { state }: Driver, vc: VC) {
  if (!engine_ready) return 'engine';
  if (vc.missing) return vc.state === VCState.Restart ? 'vc_restart' : 'vc';
  if (machine.driver && state === State.Installing) return 'driver_running';
  if (machine.driver && state === State.Restart) return 'driver_done';
  if (machine.driver && (state === State.Failed || state === State.Refused)) return 'driver_failed';
  if (machine.driver && state === State.Blocked) return 'driver_blocked';
  if (machine.driver) return machine.driver === 'old' ? 'driver_old' : 'driver_missing';
  return !best ? 'none' : best.fit.status === Status.Slow ? 'slow' : 'good';
}

export function MachineStep({ view, starters, driver, vc, checking, onCheck, fast, fastOn, onFast }: Props) {
  const head = headOf(view, starters, driver, vc);
  return (
    <>
      <StepHead title={t(`welcome.machine_${head}`)} text={t(`welcome.machine_${head}_text`)} />
      <MachineCard machine={view.machine} big quiet={!!view.machine.driver} />
      <MachineParts machine={view.machine} engineReady={view.engine_ready} driver={driver} vc={vc} checking={checking} onCheck={onCheck} />
      {fast && <FastOffer fast={fast} usual={starters.best} on={fastOn} onSwitch={onFast} />}
    </>
  );
}

export const MachineLooking = () => (
  <>
    <StepHead title={t('welcome.looking')} text={t('welcome.looking_text')} />
    <PartsLooking />
  </>
);
