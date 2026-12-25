import { WebAccess, WebService } from '../api/localai/internal/api';
import type { Site } from '../api/localai/internal/web';
import { unwrap } from './call';
import { useAppEvent } from './use-app-event';
import { useCall } from './use-call';

const load = () => unwrap(WebService.GetWebAccess(), new WebAccess());

/** The lists of websites and the search services, kept up to date. */
export function useWebAccess() {
  const access = useCall(load);
  useAppEvent('web.changed', access.reload);
  return access;
}

export const sitesOf = ({ groups }: WebAccess): Site[] => groups.flatMap(({ sites }) => sites);
/** Like Go: a name with www. in front is the same website. */
const bare = (host: string) => host.replace(/^www\./, '');
export const covers = (sites: Site[], host: string) => sites.some((site) => bare(host) === bare(site.host) || (site.subdomains && host.endsWith(`.${site.host}`)));
