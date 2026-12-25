import type { ReactNode } from 'react';
import { PageHeader, PANEL } from '../../layout/page-panel';
import { t } from '../../lib/translate';

type PanelProps = { title?: string; subtitle?: string; onBack: () => void; steps?: ReactNode; say?: string; buttons?: ReactNode; children: ReactNode };

export function Panel({ title = t('fashion.title'), subtitle = t('fashion.subtitle'), onBack, steps, say, buttons, children }: PanelProps) {
  return (
    <main className={`${PANEL} relative flex-1`}>
      <PageHeader title={title} subtitle={subtitle} onBack={onBack} actions={steps} />
      <div className="min-h-0 flex-1 overflow-y-auto p-5">
        <div className="mx-auto flex max-w-[1040px] flex-col gap-4">{children}</div>
      </div>
      {(say || buttons) && (
        <footer className="flex min-h-14 shrink-0 flex-wrap items-center gap-2 border-t border-border px-5 py-2.5">
          <span className="min-w-0 flex-1 text-[13px] text-text-secondary">{say}</span>
          {buttons}
        </footer>
      )}
    </main>
  );
}
