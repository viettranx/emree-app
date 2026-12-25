import type { LucideIcon } from 'lucide-react';
import { useState } from 'react';
import type { Issue } from '../../api/localai/internal/workflows/translate';
import { Button } from '../../components/button';
import { Note } from '../../components/note';
import { t } from '../../lib/translate';
import { tellIssue } from './problem-text';

const FIRST = 3;
const MORE = 20;

type Props = { tone: 'warn' | 'muted'; icon: LucideIcon; title: string; text: string; issues: Issue[]; /** Each paragraph has its own reason. */ reasons?: boolean };

/** Paragraphs to look at, a few at a time: a document can have hundreds of them. */
export function IssueList({ tone, icon, title, text, issues, reasons = false }: Props) {
  const [shown, setShown] = useState(FIRST);
  if (issues.length === 0) return null;
  const rest = issues.length - shown;
  return (
    <Note tone={tone} icon={icon} title={title}>
      {text}
      <ul className="mt-2 flex max-h-72 flex-col overflow-y-auto border-t border-border">
        {issues.slice(0, shown).map((issue) => (
          <li key={`${issue.part ?? ''}:${issue.block}`} className="border-b border-border py-1.5 [overflow-wrap:anywhere] last:border-b-0">
            <span className="block">“{issue.excerpt}”</span>
            {reasons && <span className="block text-caption text-text-secondary">{tellIssue(issue)}</span>}
          </li>
        ))}
      </ul>
      {rest > 0 && <Button size="sm" className="mt-1.5" onClick={() => setShown(shown + MORE)}>{t('issue.more', { n: String(Math.min(rest, MORE)) })}</Button>}
    </Note>
  );
}
