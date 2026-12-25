import { StepState, type Step } from '../../api/localai/internal/agent';
import { SiteLine } from '../../components/site-line';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { SCROLL } from './step-change';
import { plain, whyFailed } from './step-text';

/** What was searched and found, or which page was read and how much of it. All of it is text from the web: nothing in it can be pressed or loaded. */
export function WebStepDetails({ step }: { step: Step }) {
  const { tool, state, query, url, code, detail, cut, sites } = step;
  const done = state === StepState.Done;
  const title = plain(sites[0]?.title ?? '');
  return (
    <>
      {state === StepState.Failed && <p>{whyFailed(step)}</p>}
      {tool === 'web_search' && done && <Found step={step} />}
      <dl className="empty:hidden grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 [overflow-wrap:anywhere]">
        {tool === 'web_search' && !done && query && <Fact name={t('web.fact_words')}>{plain(query)}</Fact>}
        {tool === 'web_read' && done && title && <Fact name={t('web.fact_title')}>{title}</Fact>}
        {tool === 'web_read' && url && <Fact name={t('web.address')}>{plain(url)}</Fact>}
        {code === 'web_redirect' && detail && <Fact name={t('web.fact_leads_to')}>{plain(detail)}</Fact>}
        {tool === 'web_read' && done && <Fact name={t('web.fact_read')}>{t(cut ? 'web.read_part' : 'web.read_all')}</Fact>}
      </dl>
    </>
  );
}

function Fact({ name, children }: { name: string; children: string }) {
  return (
    <>
      <dt className="whitespace-nowrap text-text-secondary">{name}</dt>
      <dd>{children}</dd>
    </>
  );
}

function Found({ step: { sites } }: { step: Step }) {
  if (sites.length === 0) return <p>{t('web.found_none')}</p>;
  return (
    <ul tabIndex={0} aria-label={t('step.found')} className={cn(SCROLL, 'flex flex-col gap-2.5 px-2.5 py-2')}>
      {sites.map(({ host, title }, i) => <li key={i}><SiteLine host={plain(host)} detail={plain(title)} /></li>)}
    </ul>
  );
}
