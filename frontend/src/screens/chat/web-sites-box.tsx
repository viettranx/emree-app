import { Check, Pin, Settings2, X } from 'lucide-react';
import { use, useRef, type RefObject } from 'react';
import { WebService } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { IconButton } from '../../components/icon-button';
import { Popover } from '../../components/popover';
import { SiteTile } from '../../components/site-line';
import { StateIcon } from '../../components/state-icon';
import { unwrap } from '../../lib/call';
import { OpenWebSites } from '../../lib/open-web-sites';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { covers, sitesOf, useWebAccess } from '../../lib/use-web-access';
import { useChatStore } from './chat-context';

type Props = { session: string; on: boolean; sites: string[]; trigger: RefObject<HTMLButtonElement | null>; onClose: (returnFocus: boolean) => void };

/** The websites that open in this conversation. One can be kept for every conversation, or taken back. */
export function WebSitesBox({ session, on, sites, trigger, onClose }: Props) {
  const { web } = useChatStore();
  const { state } = useWebAccess();
  const { busy, run } = useAction();
  const openSettings = use(OpenWebSites);
  const manage = useRef<HTMLButtonElement>(null);
  const listed = state.status === 'ready' ? sitesOf(state.data) : null;

  // The pressed button goes away, so the keyboard goes on from the one that always stays.
  const change = async (action: () => Promise<void>, done: string) => {
    if (await run(action, done)) manage.current?.focus({ preventScroll: true });
  };
  const keep = (host: string) => change(async () => void (await unwrap(WebService.AllowSite(host, false), false)), t('web.kept', { host }));
  const close = (host: string) => change(() => web.closeSite(session, host), t('web.closed', { host }));

  return (
    <Popover label={t('web.here')} trigger={trigger} onClose={onClose}>
      <div className="w-[320px] p-1.5 text-[13px]">
        <h2 className="font-semibold">{t('web.here')}</h2>
        <p className="mt-0.5 text-caption text-text-secondary">{t('web.here_only')}</p>
        <ul className="mt-2 flex max-h-56 flex-col overflow-y-auto">
          {sites.map((host) => (
            <li key={host} className="flex items-center gap-2 py-1">
              <SiteTile host={host} />
              <span title={host} className="min-w-0 flex-1 truncate font-medium">{host}</span>
              {listed && covers(listed, host)
                ? <StateIcon icon={Check} tone="ready" label={t('web.always')} />
                : <IconButton size="sm" icon={Pin} label={t('web.keep', { host })} disabled={busy} onClick={() => void keep(host)} />}
              <IconButton size="sm" icon={X} label={t('web.close', { host })} disabled={busy} className="hover:bg-error/10! hover:text-error!" onClick={() => void close(host)} />
            </li>
          ))}
          {sites.length === 0 && <li className="py-1 text-text-secondary">{t('web.here_none')}</li>}
        </ul>
        <hr className="my-2 border-border" />
        {/* It has its room before the number is known, so the box does not move. */}
        <p className="min-h-5">{!on ? t('web.others_ask') : listed && t('web.listed', { n: String(listed.length) })}</p>
        <Button
          ref={manage}
          size="sm"
          variant="ghost"
          icon={Settings2}
          className="mt-2 -ml-1.5"
          onClick={() => {
            onClose(true);
            openSettings();
          }}
        >
          {t('web.manage')}
        </Button>
      </div>
    </Popover>
  );
}
