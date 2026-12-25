import { ChevronDown, Globe } from 'lucide-react';
import { useRef, useState, useSyncExternalStore } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { useToast } from '../../components/toast';
import { messageOf } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { useSetting, useSettings } from '../../lib/settings-context';
import { t } from '../../lib/translate';
import { useChatStore } from './chat-context';
import { useWebIn } from './use-web';
import { WebSitesBox } from './web-sites-box';

type Props = { session: string; bot: Bot };

/** The globe beside the message: whether the assistant may use the web in this conversation, and which websites it opens here. */
export function WebButton({ session, bot }: Props) {
  const here = useWebIn(session, bot);
  const { web } = useChatStore();
  const toast = useToast();
  const offline = useSetting('network.offline_mode') === true;
  const [open, setOpen] = useState(false);
  const chevron = useRef<HTMLButtonElement>(null);
  if (!here) return null;
  const { on, sites, known } = here;
  const list = on || sites.length > 0; // a single website can be allowed while the globe is off, and has to be found again
  const tip = t(offline ? 'web.tip_offline' : on ? 'web.tip_on' : 'web.tip_off');
  return (
    <span className={cn('inline-flex shrink-0 items-center rounded-lg', on && 'bg-accent/15 ring-1 ring-inset ring-accent/40')}>
      <IconButton
        icon={Globe}
        label={t('web.use')}
        data-tip={tip}
        aria-description={tip}
        aria-pressed={on}
        disabled={!known}
        className={cn(on && 'text-accent! hover:bg-accent/10!', list && 'w-7! justify-end! rounded-r-none! pr-0.5!')}
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => {
          setOpen(false);
          web.turn(session, !on).catch((error: unknown) => toast(messageOf(error), 'err'));
        }}
      />
      {list && (
        <button
          ref={chevron}
          type="button"
          aria-label={t('web.here')}
          data-tip={t('web.here')}
          aria-haspopup="dialog"
          aria-expanded={open}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => setOpen(!open)}
          className={cn('flex h-9 w-6 cursor-pointer items-center rounded-r-lg pl-1 transition-colors', on ? 'text-accent hover:bg-accent/10' : 'text-text-secondary hover:bg-surface-tertiary', FOCUS)}
        >
          <ChevronDown className="size-3" aria-hidden />
        </button>
      )}
      {open && (
        <WebSitesBox
          session={session}
          on={on}
          sites={sites}
          trigger={chevron}
          onClose={(returnFocus) => {
            setOpen(false);
            if (returnFocus) chevron.current?.focus();
          }}
        />
      )}
    </span>
  );
}

/** Above the message, until the person has understood it once. */
export function WebNote({ session, bot }: Props) {
  const here = useWebIn(session, bot);
  const { web } = useChatStore();
  const explaining = useSyncExternalStore(web.subscribe, () => web.state.explaining);
  const { save } = useSettings();
  if (useSetting('web.explained') !== false || !here?.on || !explaining) return null;
  const understood = () => {
    web.understood();
    void save('web.explained', true);
  };
  return (
    <div role="status" className="mx-auto mb-2 max-w-[660px] rounded-xl bg-surface-primary">
      <Note tone="info" icon={Globe} title={t('web.explain_title')} action={<Button size="sm" onClick={understood}>{t('web.explain_ok')}</Button>}>
        {t('web.explain_text')}
      </Note>
    </div>
  );
}
