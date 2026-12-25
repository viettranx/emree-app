import { Hand, type LucideIcon } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Answer } from '../../api/localai/internal/agent';
import { Button } from '../../components/button';

export type OnAnswer = (answer: Answer) => Promise<void>;
type Choice = { answer: Answer; label: string; icon: LucideIcon };

type Props = {
  title: string;
  choices: readonly Choice[];
  /** The answer that stands out. Without it, the last one: what most people want. */
  main?: Answer;
  onAnswer: OnAnswer;
  children: ReactNode;
};

/** Asks before a step is taken. The answer goes on by itself afterwards. It never takes the focus. */
export function ApprovalCard({ title, choices, main = choices.at(-1)?.answer, onAnswer, children }: Props) {
  const [sent, setSent] = useState<Answer | null>(null);
  const answer = async (chosen: Answer) => {
    setSent(chosen);
    await onAnswer(chosen);
    setSent(null); // still here: it did not arrive
  };
  return (
    <section aria-label={title} className="@container flex flex-col gap-2.5 rounded-xl border border-warning/40 bg-warning/10 p-2.5 text-[13px]">
      <h3 className="flex items-center gap-1.5 font-semibold">
        <Hand className="size-4 shrink-0 text-warning" aria-hidden />
        {title}
      </h3>
      {children}
      <div className="flex flex-wrap justify-end gap-1.5">
        {choices.map(({ answer: one, label, icon }) => (
          <Button key={one} size="sm" variant={one === main ? 'primary' : 'secondary'} icon={icon} loading={sent === one} disabled={sent !== null} onClick={() => void answer(one)}>{label}</Button>
        ))}
      </div>
    </section>
  );
}
