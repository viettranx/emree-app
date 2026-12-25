import { Check, X } from 'lucide-react';
import { Answer, type Step } from '../../api/localai/internal/agent';
import { FileBadge } from '../../components/file-badge';
import { t } from '../../lib/translate';
import { ApprovalCard, type OnAnswer } from './approval-card';
import { StepChange } from './step-change';
import { askTitle, splitPath } from './step-text';

const CHOICES = [
  { answer: Answer.No, label: t('step.no'), icon: X },
  { answer: Answer.Once, label: t('step.yes'), icon: Check },
];

/** Asks before a file is changed: which one, where it is, and every line that would be different. */
export function StepApproval({ step, onAnswer }: { step: Step; onAnswer: OnAnswer }) {
  const { name, place } = splitPath(step.path);
  const isNew = step.tool === 'create_file';
  return (
    <ApprovalCard title={askTitle(step)} choices={CHOICES} onAnswer={onAnswer}>
      <div className="flex min-w-0 items-center gap-3 rounded-xl border border-border bg-surface-primary px-3 py-2.5">
        <span className="hidden @min-[300px]:block"><FileBadge name={name} /></span>
        <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <b className="block font-semibold">{name}</b>
          <span className="block text-caption text-text-secondary">{t(isNew ? 'step.new_in' : 'step.in', { place })}</span>
        </div>
      </div>
      <StepChange step={step} />
      {step.loses_look && <p className="text-caption text-text-secondary">{t('step.loses_look')}</p>}
      {!isNew && <p className="text-caption text-text-secondary">{t('step.old_will_be_kept')}</p>}
    </ApprovalCard>
  );
}
