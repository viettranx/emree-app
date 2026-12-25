import { Check, Globe, Search, X } from 'lucide-react';
import { Answer, type Step } from '../../api/localai/internal/agent';
import { SiteLine } from '../../components/site-line';
import { cn } from '../../lib/class-names';
import { t, type TextKey } from '../../lib/translate';
import { ApprovalCard, type OnAnswer } from './approval-card';
import { SCROLL } from './step-change';
import { askTitle, plain } from './step-text';
import { readableAddress } from './web-step-text';

const CHOICES = [
  { answer: Answer.No, label: t('web.no'), icon: X },
  { answer: Answer.Once, label: t('web.once'), icon: Check },
  { answer: Answer.InChat, label: t('web.in_chat'), icon: Globe },
];

/** Why this is asked, in the words of the person. */
const WHY: Record<string, TextKey> = { new_site: 'web.ask_new_site', after_files: 'web.ask_after_files', made_address: 'web.ask_made_address' };

/** Asks before anything is sent to the web, and shows exactly what would be sent: the words of a search, or the address of a page. */
export function WebApproval({ step, onAnswer }: { step: Step; onAnswer: OnAnswer }) {
  // An address the assistant wrote itself may carry something of the person: the smallest right stands out.
  const main = step.reason === 'made_address' ? Answer.Once : Answer.InChat;
  return (
    <ApprovalCard title={askTitle(step)} choices={CHOICES} main={main} onAnswer={onAnswer}>
      {step.tool === 'web_search' ? (
        <div className="flex min-w-0 items-start gap-2.5 rounded-xl border border-border bg-surface-primary px-3 py-2.5">
          <Search className="mt-0.5 size-4 shrink-0 text-text-muted" aria-hidden />
          <div className="min-w-0 flex-1">
            <span className="block text-caption text-text-secondary">{t('web.words')}</span>
            <b className="block font-semibold [overflow-wrap:anywhere]">{plain(step.query)}</b>
          </div>
        </div>
      ) : step.reason === 'made_address' ? <MadeAddress step={step} /> : <SiteLine framed host={plain(step.host)} detail={plain(step.url)} />}
      <p className="text-caption text-text-secondary">{t(WHY[step.reason] ?? 'web.ask_off')}</p>
    </ApprovalCard>
  );
}

/** The whole address, also what is written in it as signs, because something of the person could be hidden there. */
function MadeAddress({ step: { host, url } }: { step: Step }) {
  const readable = readableAddress(url);
  return (
    <>
      <SiteLine framed host={plain(host)} />
      <Part title={t('web.address')} text={plain(url)} />
      {readable && <Part title={t('web.address_readable')} text={readable} />}
    </>
  );
}

function Part({ title, text }: { title: string; text: string }) {
  return (
    <div>
      <p className="mb-1 text-caption text-text-secondary">{title}</p>
      <p tabIndex={0} role="group" aria-label={title} className={cn(SCROLL, 'px-2.5 py-1.5 [overflow-wrap:anywhere]')}>{text}</p>
    </div>
  );
}
