import { Download, FileCode, FileSpreadsheet, FileText, FileType } from 'lucide-react';
import { useRef, useState } from 'react';
import type { Source } from '../../api/localai/internal/agent';
import { ChatService } from '../../api/localai/internal/api';
import { IconButton } from '../../components/icon-button';
import { MenuList } from '../../components/menu';
import { useToast } from '../../components/toast';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { answerName, answerPage, answerText, hasTable } from './answer-file';

const KINDS = [
  { kind: 'docx', icon: FileText },
  { kind: 'pdf', icon: FileType },
  { kind: 'csv', icon: FileSpreadsheet },
  { kind: 'md', icon: FileCode },
] as const;

/** Asks which kind of file to make of an answer. A table file is only offered when there is a table. */
export function SaveAnswer({ text, sources }: { text: string; sources: Source[] }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const toast = useToast();
  const { busy, run } = useAction();
  const close = (returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  };
  const save = (kind: (typeof KINDS)[number]['kind']) => void run(async () => {
    const whole = answerText(text, sources);
    const name = await unwrap(ChatService.SaveAnswer(answerName(text), kind, kind === 'md' ? `${whole}\n` : answerPage(whole)), '');
    if (name) toast(t('chat.saved', { name }));
  });
  return (
    <>
      <IconButton ref={trigger} size="sm" icon={Download} label={t('chat.save')} disabled={busy} aria-busy={busy || undefined} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} />
      {open && (
        <MenuList
          label={t('chat.save')}
          trigger={trigger}
          onClose={close}
          items={KINDS.filter(({ kind }) => kind !== 'csv' || hasTable(text)).map(({ kind, icon }) => ({ label: t(`chat.save_${kind}`), hint: t(`chat.save_${kind}_hint`), icon, onSelect: () => save(kind) }))}
        />
      )}
    </>
  );
}
