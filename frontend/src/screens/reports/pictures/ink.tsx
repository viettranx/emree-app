import type { ReactNode } from 'react';

/** The colours of the drawings, all from the theme. */
export const INK = {
  accent: 'var(--color-accent)',
  good: 'var(--color-success)',
  goodText: 'var(--color-success-text)',
  warn: 'var(--color-warning)',
  warnText: 'var(--color-warning-text)',
  bad: 'var(--color-error)',
  blue: 'var(--color-chart-2)',
  text: 'var(--color-text-primary)',
  quiet: 'var(--color-text-muted)',
  line: 'var(--color-border)',
  empty: 'var(--color-surface-tertiary)',
  paper: 'var(--color-surface-popover)',
};

type BoxProps = { x: number; y: number; w: number; h: number; fill: string; opacity?: number; rx?: number };
export const Box = ({ x, y, w, h, fill, opacity, rx = 2.5 }: BoxProps) => <rect x={x} y={y} width={w} height={h} rx={rx} fill={fill} opacity={opacity} />;

type LineProps = { from: [number, number]; to: [number, number]; stroke?: string; width?: number; dash?: string };
export const Line = ({ from, to, stroke = INK.line, width, dash }: LineProps) => <path d={`M${from.join(' ')}L${to.join(' ')}`} stroke={stroke} strokeWidth={width} strokeDasharray={dash} />;

type WordsProps = { x: number; y: number; fill?: string; bold?: boolean; size?: number; anchor?: 'start' | 'middle' | 'end'; children: ReactNode };
export const Words = ({ x, y, fill = INK.text, bold = false, size = 13.6, anchor = 'start', children }: WordsProps) => <text x={x} y={y} fontSize={size} fontWeight={bold ? 650 : 450} fill={fill} textAnchor={anchor}>{children}</text>;

export const Curve = ({ points, stroke }: { points: [number, number][]; stroke: string }) => <polyline points={points.map((one) => one.join()).join(' ')} fill="none" stroke={stroke} strokeWidth={2.5} strokeLinejoin="round" strokeLinecap="round" />;

/** A drawn tick box, so a list of tasks is known at a glance. */
export const Tick = ({ x, y, on }: { x: number; y: number; on: boolean }) => (
  <>
    <rect x={x} y={y} width={15} height={15} rx={4.5} fill={on ? INK.good : 'none'} stroke={on ? INK.good : INK.quiet} strokeWidth={1.5} />
    {on && <path d={`m${x + 4} ${y + 7.8} 2.5 2.5 4.7-5`} fill="none" stroke={INK.paper} strokeWidth={1.9} strokeLinecap="round" strokeLinejoin="round" />}
  </>
);
