import { StepState } from '../api/localai/internal/agent';
import { cn, FOCUS } from '../lib/class-names';
import { t } from '../lib/translate';
import { useUpdate } from '../lib/use-update';
import { useChat } from '../screens/chat/chat-context';
import { onWeb } from '../screens/chat/step-text';
import { useChatBot, useWebIn } from '../screens/chat/use-web';
import { LiveFooter } from './privacy-footer';

type Props = { /** The conversation on screen, '' for a new one, null on any other page. */ session: string | null; offlineMode: boolean; onOpen: () => void; onOpenModels: () => void; onOpenAbout: () => void };

/** The line at the bottom of the window. It never says "offline" while an assistant may use the web without a question. */
export function ShellFooter({ session, onOpenAbout, ...rest }: Props) {
  const web = useWebIn(session ?? '', useChatBot(session ?? ''));
  // An answer goes on while the person looks elsewhere.
  const working = useChat(({ running, live }) => running !== null && !!live[running]?.steps.some(({ tool, state }) => onWeb(tool) && state === StepState.Running));
  const here = session === null ? null : web;
  const words = here?.on ? t('privacy.web_on') : working ? t('privacy.web_working') : here?.sites.length ? t('privacy.web_sites', { n: String(here.sites.length) }) : undefined;
  return <LiveFooter {...rest} web={words} version={<VersionTag onOpen={onOpenAbout} />} />;
}

/** The version of the app, which turns into a call when there is a newer one. */
function VersionTag({ onOpen }: { onOpen: () => void }) {
  const { now } = useUpdate();
  if (!now) return null;
  const { newest } = now;
  return (
    <button type="button" onClick={onOpen} data-tip={t('about.version', { version: now.version })} className={cn('shrink-0 cursor-pointer rounded tabular-nums', newest ? 'bg-accent/12 px-2 py-0.5 font-medium text-accent hover:bg-accent/20' : 'text-text-muted hover:text-text-primary', FOCUS)}>
      {newest ? t('update.there', { version: newest }) : `v${now.version}`}
    </button>
  );
}
