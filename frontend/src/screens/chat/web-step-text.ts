import { Source, StepState, type Step } from '../../api/localai/internal/agent';
import { t, type TextKey } from '../../lib/translate';
import { plain } from './step-text';

/** The codes that mean something else on the web, or are known only there. */
const WHY: Record<string, TextKey> = {
  web_offline: 'web.why_offline',
  web_no_network: 'web.why_no_network',
  web_blocked: 'web.why_blocked',
  web_local: 'web.why_local',
  web_refused_by_site: 'web.why_refused_by_site',
  web_too_large: 'web.why_too_large',
  web_not_text: 'web.why_not_text',
  web_redirect: 'web.why_redirect',
  web_busy: 'web.why_busy',
  web_timeout: 'web.why_timeout',
  web_not_found: 'web.why_not_found',
  web_no_key: 'web.why_no_key',
  unavailable: 'web.why_unavailable',
  bad_request: 'web.why_bad_request',
  timeout: 'web.why_no_answer',
};
/** A search speaks with a search service and not with a page. */
const WHY_SEARCH: Record<string, TextKey> = {
  web_refused_by_site: 'web.why_search',
  web_too_large: 'web.why_search',
  web_not_text: 'web.why_search',
  web_not_found: 'web.why_search',
  web_timeout: 'web.why_search',
  bad_request: 'step.why_bad_request',
};
export const whyWebFailed = ({ tool, code }: Step): TextKey | undefined => (tool === 'web_search' ? WHY_SEARCH[code] : undefined) ?? WHY[code];

const SHORT: Record<string, TextKey> = { web_no_network: 'web.short_no_network', web_offline: 'web.short_offline', web_busy: 'web.short_busy' };

/** The app or the person does not allow it. That is no fault, so it does not look like one. */
export const isBarred = ({ state, code }: Step) => state === StepState.Failed && (code === 'web_local' || code === 'web_blocked');

const place = ({ host, url }: Step) => plain(host || url.replace(/^https?:\/\//, ''));

/** What a step on the web is about, next to its title. */
export function webAbout(step: Step): string {
  const { tool, state, code, query, total } = step;
  if (tool === 'web_read') return place(step);
  const short = state === StepState.Failed && SHORT[code];
  return short ? t(short) : t(state === StepState.Done ? 'step.count_search_files' : 'step.query', { name: plain(query), n: String(total) });
}

/** For a screen reader: what waits for an answer. */
export const webAsked = (step: Step) => (step.tool === 'web_read' ? place(step) : plain(step.query));

/** An address with its %C3%A1 written as letters, or null when it reads the same. Signs that cannot be seen are made visible. */
export function readableAddress(url: string): string | null {
  const readable = url.replace(/(?:%[0-9a-f]{2})+/gi, (signs) => {
    try {
      return decodeURIComponent(signs);
    } catch {
      return signs;
    }
  });
  return readable === url ? null : readable.replace(/[\p{Cc}\p{Cf}]/gu, '\ufffd');
}

/** The pages read until now, numbered as Go does: the finished answer brings its own list. */
export function sourcesSoFar(steps: Step[]): Source[] {
  const sources: Source[] = [];
  for (const { tool, state, sites: [page] } of steps)
    if (tool === 'web_read' && state === StepState.Done && page && !sources.some(({ url }) => url === page.url)) sources.push(new Source({ n: sources.length + 1, ...page }));
  return sources;
}
