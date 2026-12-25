import { ArrowLeft } from 'lucide-react';
import { useEffect, useRef, type ReactNode } from 'react';
import { IconButton } from '../components/icon-button';
import { t } from '../lib/translate';

export const PANEL = 'flex min-h-0 min-w-0 flex-col overflow-hidden floating-panel';

type HeaderProps = {
  title: string;
  subtitle?: string;
  onBack?: () => void;
  /** The button that led here is gone, so the title takes the focus and the keyboard goes on from it. */
  focusTitle?: boolean;
  actions?: ReactNode;
};

/** The title bar, which also moves the window. */
export function PageHeader({ title, subtitle, onBack, focusTitle = false, actions }: HeaderProps) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (focusTitle && document.activeElement === document.body) heading.current?.focus();
  }, [focusTitle]);
  return (
    <header className="window-drag flex min-h-14 shrink-0 items-center gap-2 border-b border-border px-4 py-2">
      {onBack && <IconButton icon={ArrowLeft} label={t('common.back')} onClick={onBack} />}
      <div className="min-w-0 flex-1">
        <h1 ref={heading} tabIndex={-1} className="truncate text-heading outline-none" title={onBack && title}>{title}</h1>
        {subtitle && <p className="text-caption text-text-muted">{subtitle}</p>}
      </div>
      {actions}
    </header>
  );
}

export function PagePanel({ children, ...header }: HeaderProps & { children: ReactNode }) {
  return (
    <main className={`${PANEL} relative flex-1`}>
      <PageHeader {...header} />
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <div className="mx-auto flex max-w-[1040px] flex-col gap-4">{children}</div>
      </div>
    </main>
  );
}
