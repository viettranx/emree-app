import { Copy } from 'lucide-react';
import type { ReactNode } from 'react';
import { IconButton } from '../../components/icon-button';
import { useCopyText } from '../../lib/copy-text';
import { t } from '../../lib/translate';

export function CodeBlock({ code, language, caret }: { code: string; language: string; caret: ReactNode }) {
  const copy = useCopyText();
  return (
    <div className="overflow-hidden rounded-lg border border-border bg-surface-tertiary/40">
      <div className="flex items-center border-b border-border py-0.5 pl-3 pr-1 text-caption text-text-secondary">
        <span className="min-w-0 flex-1 truncate" title={language}>{language}</span>
        <IconButton size="sm" icon={Copy} label={t('chat.copy_code')} onClick={() => void copy(code)} />
      </div>
      <pre className="whitespace-pre-wrap px-3 py-2 font-mono text-[12.5px] leading-relaxed [overflow-wrap:anywhere]"><code>{code}{caret}</code></pre>
    </div>
  );
}
