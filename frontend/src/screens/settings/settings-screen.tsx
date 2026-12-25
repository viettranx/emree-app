import { FolderLock, Globe, HardDrive, Info, ShieldCheck, SlidersHorizontal, type LucideIcon } from 'lucide-react';
import { useEffect, useRef, type ComponentType } from 'react';
import type { AppInfo } from '../../api/localai/internal/api';
import { PANEL } from '../../layout/page-panel';
import { cn, FOCUS } from '../../lib/class-names';
import { t, type TextKey } from '../../lib/translate';
import { AboutSection } from './about-section';
import { DataSection } from './data-section';
import { FoldersSection } from './folders-section';
import { GeneralSection } from './general-section';
import { NetworkSection } from './network-section';
import { WebSection } from './web-section';

type Section = { id: string; title: TextKey; icon: LucideIcon; Body: ComponentType<{ info: AppInfo }> };

/** A new section is one more line here. */
const SECTIONS = [
  { id: 'general', title: 'general.title', icon: SlidersHorizontal, Body: GeneralSection },
  { id: 'folders', title: 'folders.title', icon: FolderLock, Body: FoldersSection },
  { id: 'web', title: 'sites.title', icon: Globe, Body: WebSection },
  { id: 'data', title: 'data.title', icon: HardDrive, Body: DataSection },
  { id: 'network', title: 'network.title', icon: ShieldCheck, Body: NetworkSection },
  { id: 'about', title: 'about.title', icon: Info, Body: AboutSection },
] as const satisfies readonly Section[];

export type SectionId = (typeof SECTIONS)[number]['id'];

type Props = { info: AppInfo; section: SectionId; onSection: (section: SectionId) => void };

export function SettingsScreen({ info, section, onSection }: Props) {
  const heading = useRef<HTMLHeadingElement>(null);
  // The button that led here may be gone, so the keyboard continues from the top of this page.
  useEffect(() => heading.current?.focus({ preventScroll: true }), []);
  const { title, Body } = SECTIONS.find((one) => one.id === section) ?? SECTIONS[0];
  return (
    <main className={`${PANEL} relative flex-1`}>
      <div className="flex min-h-0 flex-1">
        <nav className="flex w-[218px] shrink-0 flex-col gap-0.5 overflow-y-auto border-r border-border p-3" aria-label={t('settings.sections')}>
          <div className="window-drag px-2 pb-2 pt-1">
            <h1 ref={heading} tabIndex={-1} className="w-fit text-heading outline-none">{t('settings.title')}</h1>
          </div>
          {SECTIONS.map(({ id, title: name, icon: Icon }) => (
            <button
              key={id}
              type="button"
              onClick={() => onSection(id)}
              aria-current={id === section ? 'page' : undefined}
              className={cn(
                'flex min-h-9 cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-left text-[13px] font-medium transition-colors',
                id === section ? 'bg-surface-tertiary text-text-primary' : 'text-text-secondary hover:bg-surface-tertiary/70 hover:text-text-primary',
                FOCUS,
              )}
            >
              <Icon className={cn('size-4 shrink-0', id === section && 'text-accent')} aria-hidden />
              <span>{t(name)}</span>
            </button>
          ))}
        </nav>
        {/* The key gives every section a fresh scroll position. */}
        <div key={section} className="min-w-0 flex-1 overflow-y-auto p-5">
          <div className="mx-auto flex max-w-[720px] flex-col gap-4">
            <h2 className="text-[18px] font-semibold">{t(title)}</h2>
            <Body info={info} />
          </div>
        </div>
      </div>
    </main>
  );
}
