import type { LucideIcon } from 'lucide-react';
import type { ComponentProps } from 'react';
import { cn, FOCUS } from '../lib/class-names';

type Props = Omit<ComponentProps<'button'>, 'children' | 'aria-label'> & { icon: LucideIcon; label: string; size?: 'sm' | 'md' };

/** A button with only an icon. The label is its name and its tooltip. */
export function IconButton({ icon: Icon, label, size = 'md', className, ...rest }: Props) {
  return (
    <button
      type="button"
      aria-label={label}
      data-tip={label}
      className={cn(
        'grid shrink-0 cursor-pointer place-items-center rounded-[var(--radius-control)] text-text-secondary transition-colors duration-150 hover:bg-surface-tertiary hover:text-text-primary disabled:cursor-not-allowed disabled:opacity-40',
        size === 'sm' ? 'size-8' : 'size-9',
        FOCUS,
        className,
      )}
      {...rest}
    >
      <Icon className="size-4 shrink-0" aria-hidden />
    </button>
  );
}
