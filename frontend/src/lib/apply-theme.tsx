import { useLayoutEffect } from 'react';
import { useMediaQuery } from './use-media-query';

export const THEMES = ['light', 'dark', 'system'] as const;
export type Theme = (typeof THEMES)[number];

export const asTheme = (value: unknown): Theme => THEMES.find((theme) => theme === value) ?? 'system';

/** Whether the page is dark with this theme. "system" follows the machine while the app is open. */
export function useDark(theme: Theme): boolean {
  const systemIsDark = useMediaQuery('(prefers-color-scheme: dark)');
  return theme === 'dark' || (theme === 'system' && systemIsDark);
}

/** ApplyTheme puts the theme on the page. */
export function ApplyTheme({ theme }: { theme: Theme }) {
  const dark = useDark(theme);
  // Before painting, so the other theme never flashes.
  useLayoutEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
  }, [dark]);
  return null;
}
