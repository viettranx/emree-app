import { Markdown } from './markdown';
import { plainMath } from './plain-math';

/** The words of an assistant. */
export function TextBubble({ text, writing = false }: { text: string; writing?: boolean }) {
  if (!text.trim()) return null; // some models write empty lines before they use a tool
  return (
    <div className="w-fit max-w-full rounded-[4px_14px_14px_14px] border border-border bg-surface-primary px-4 py-3 shadow-sm dark:bg-surface-secondary">
      <Markdown text={plainMath(text)} writing={writing} />
    </div>
  );
}
