import { Copy, FileText, Image, RefreshCw, TriangleAlert, X } from 'lucide-react';
import { useState, type RefObject } from 'react';
import type { File } from '../../api/localai/internal/workflows/chat';
import { MenuList, type MenuItem } from '../../components/menu';
import { cn, FOCUS } from '../../lib/class-names';
import { useCopyText } from '../../lib/copy-text';
import { t } from '../../lib/translate';

/** The ending stays readable when a long name is shortened. */
export function splitName(name: string): { stem: string; ending: string } {
  const dot = name.lastIndexOf('.');
  return dot > 0 ? { stem: name.slice(0, dot), ending: name.slice(dot) } : { stem: name, ending: '' };
}

/** What the pill looks like: a picture, or the kind of document. */
export const kindOf = (ending: string) => (/^\.(png|jpe?g|webp)$/i.test(ending) ? 'picture' : ending.slice(1).toLowerCase());

const ICON = 'size-3.5 shrink-0';

/** A file inside a sentence. In the message box copies of an empty one are filled by pillNode, so its parts carry names. */
export function FilePill({ file, inBox = false, onMenu }: { file: File; inBox?: boolean; onMenu?: (trigger: HTMLButtonElement) => void }) {
  const { stem, ending } = splitName(file.name);
  return (
    <span
      data-kind={kindOf(ending)}
      contentEditable={inBox ? false : undefined}
      className="group/pill mx-0.5 inline-flex h-7 max-w-[280px] select-none items-center rounded-full border border-border bg-surface-primary align-middle text-[13px] font-medium leading-none text-text-primary data-gone:border-error/50 data-gone:text-error dark:bg-surface-tertiary"
    >
      <button
        type="button"
        data-part="menu"
        data-tip={file.path}
        aria-haspopup="menu"
        aria-label={t('file.label', { name: file.name })}
        onClick={onMenu && ((event) => onMenu(event.currentTarget))}
        className={cn('inline-flex h-full min-w-0 cursor-pointer items-center gap-1.5 rounded-full pl-2', inBox ? 'pr-0.5' : 'pr-2.5', FOCUS)}
      >
        <FileText className={`${ICON} text-text-secondary group-data-gone/pill:hidden group-data-[kind=picture]/pill:hidden group-data-[kind=docx]/pill:text-info group-data-[kind=xlsx]/pill:text-success group-data-[kind=xlsm]/pill:text-success group-data-[kind=csv]/pill:text-success group-data-[kind=pdf]/pill:text-error`} aria-hidden />
        <Image className={`${ICON} hidden text-accent group-data-[kind=picture]/pill:block group-data-gone/pill:hidden!`} aria-hidden />
        <TriangleAlert className={`${ICON} hidden group-data-gone/pill:block`} aria-hidden />
        <span className="flex min-w-0 leading-5">
          <span data-part="stem" className="truncate">{stem}</span>
          <span data-part="ending" className="shrink-0">{ending}</span>
        </span>
      </button>
      {inBox && (
        <button type="button" data-part="drop" aria-label={t('file.drop', { name: file.name })} className={`mr-1 grid size-5 shrink-0 cursor-pointer place-items-center rounded-full text-text-secondary hover:bg-surface-tertiary hover:text-text-primary ${FOCUS}`}>
          <X className="size-3" aria-hidden />
        </button>
      )}
    </span>
  );
}

/** The pill whose menu is open. */
export type OpenPill = { trigger: RefObject<HTMLButtonElement | null>; path: string };

/** onAgain is there for a file that has to be chosen again. */
export function PillMenu({ open: { trigger, path }, onClose, onAgain }: { open: OpenPill; onClose: () => void; onAgain?: () => void }) {
  const copy = useCopyText();
  const items: MenuItem[] = [{ label: t('file.copy_path'), icon: Copy, onSelect: () => void copy(path) }];
  if (onAgain) items.unshift({ label: t('file.again'), icon: RefreshCw, onSelect: onAgain });
  const close = (returnFocus: boolean) => {
    onClose();
    if (returnFocus) trigger.current?.focus();
  };
  return <MenuList label={t('file.menu')} items={items} trigger={trigger} onClose={close} />;
}

/** A pill in a message that was sent. */
export function SentFile({ file }: { file: File }) {
  const [open, setOpen] = useState<OpenPill | null>(null);
  return (
    <>
      <FilePill file={file} onMenu={(button) => setOpen(open ? null : { trigger: { current: button }, path: file.path })} />
      {open && <PillMenu open={open} onClose={() => setOpen(null)} />}
    </>
  );
}
