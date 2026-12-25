import type { LucideIcon } from 'lucide-react';
import type { ComponentProps } from 'react';
import { cn, FOCUS } from '../lib/class-names';
import { Spinner } from './spinner';

const BASE =
  'inline-flex shrink-0 cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap rounded-[var(--radius-control)] border font-medium transition-[background-color,border-color,color,box-shadow,transform] duration-150 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-45 disabled:active:scale-100 motion-reduce:transition-none';
const VARIANT = {
  primary: 'border-accent-fill bg-accent-fill text-on-accent shadow-sm hover:bg-accent-fill-hover',
  secondary: 'border-border bg-surface-secondary text-text-primary hover:bg-surface-tertiary',
  ghost: 'border-transparent text-text-secondary hover:bg-surface-tertiary hover:text-text-primary',
  danger: 'border-danger/40 text-danger hover:bg-danger/10',
};
const SIZE = { sm: 'h-8 px-3 text-[12.5px]', md: 'h-9 px-4 text-[13px]' };

type Props = ComponentProps<'button'> & {
  variant?: keyof typeof VARIANT;
  size?: keyof typeof SIZE;
  icon?: LucideIcon;
  loading?: boolean;
};

export function Button({ variant = 'secondary', size = 'md', icon: Icon, loading = false, disabled, className, children, ...rest }: Props) {
  return (
    <button
      type="button"
      className={cn(BASE, FOCUS, VARIANT[variant], SIZE[size], className)}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      {...rest}
    >
      {loading ? <Spinner /> : Icon && <Icon className="size-3.5 shrink-0" aria-hidden />}
      <span>{children}</span>
    </button>
  );
}
