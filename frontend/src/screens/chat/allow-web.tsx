import { Globe } from 'lucide-react';
import { StepState, type Step } from '../../api/localai/internal/agent';
import type { Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useChatStore } from './chat-context';
import { onWeb } from './step-text';
import { useWebIn } from './use-web';

type Props = { session: string; bot: Bot; steps: Step[]; onRetry: () => void };

/** For a person who said no and thinks again: switches the globe on and has the question answered once more. */
export function AllowWeb({ session, bot, steps, onRetry }: Props) {
  const here = useWebIn(session, bot);
  const { web } = useChatStore();
  const { busy, run } = useAction();
  const refused = steps.some(({ tool, state, reason }) => onWeb(tool) && state === StepState.Denied && reason === 'off');
  if (!refused || !here?.known || here.on) return null;
  const allow = async () => {
    if (await run(() => web.turn(session, true))) onRetry();
  };
  return <Button size="sm" icon={Globe} loading={busy} onClick={() => void allow()}>{t('web.allow_after_all')}</Button>;
}
