import type { ReactNode } from 'react';

const bars = (list: number[]) => list.map((height, i) => <rect key={i} x={6 + i * 11} y={36 - height} width={8} height={height} rx={1.5} />);
const ROUND = { cx: 32, cy: 20, r: 12 };

/** Each form of a chart as a small drawing. */
const FORMS: Record<string, ReactNode> = {
  auto: <><g opacity={0.4}>{bars([12, 18, 10, 23, 16])}</g><path d="M46 4l1.8 4.6 4.6 1.8-4.6 1.8L46 16.8l-1.8-4.6-4.6-1.8 4.6-1.8z" /></>,
  column: bars([16, 24, 12, 30, 22]),
  stack: [16, 22, 14, 27, 20].map((height, i) => <g key={i}><rect x={6 + i * 11} y={36 - height * 0.55} width={8} height={height * 0.55} rx={1} /><rect opacity={0.45} x={6 + i * 11} y={35 - height * 1.05} width={8} height={height * 0.5} rx={1} /></g>),
  line: <path d="M6 30l12-9 11 5 12-14 17-5" fill="none" stroke="currentColor" strokeWidth={2.6} strokeLinecap="round" strokeLinejoin="round" />,
  bar: [48, 36, 25, 14].map((width, i) => <rect key={i} x={7} y={5 + i * 8.5} width={width} height={5.5} rx={1.5} />),
  share: <><rect x={6} y={9} width={24} height={8} rx={2} /><rect opacity={0.6} x={31.5} y={9} width={15} height={8} rx={2} /><rect opacity={0.3} x={48} y={9} width={10} height={8} rx={2} /><rect opacity={0.5} x={6} y={23} width={30} height={3} rx={1.5} /><rect opacity={0.5} x={6} y={30} width={22} height={3} rx={1.5} /></>,
  donut: <g fill="none" stroke="currentColor" strokeWidth={8} transform="rotate(-90 32 20)"><circle {...ROUND} strokeDasharray="40 76" /><circle {...ROUND} opacity={0.55} strokeDasharray="19 76" strokeDashoffset={-42} /><circle {...ROUND} opacity={0.28} strokeDasharray="11.5 76" strokeDashoffset={-63} /></g>,
  tree: <><rect x={6} y={5} width={26} height={30} rx={2} /><rect opacity={0.6} x={34} y={5} width={24} height={16} rx={2} /><rect opacity={0.4} x={34} y={23} width={13} height={12} rx={2} /><rect opacity={0.25} x={49} y={23} width={9} height={12} rx={2} /></>,
  calendar: [0.25, 0.5, 0.25, 1, 0.25, 0.25, 0.7, 0.25, 0.25, 0.5, 0.25, 1, 0.5, 0.25, 0.25].map((opacity, i) => <rect key={i} opacity={opacity} x={6 + (i % 5) * 10.6} y={5 + Math.floor(i / 5) * 10.6} width={9} height={9} rx={2} />),
  mirror: [15, 10, 17, 8, 13].map((height, i) => <g key={i}><rect x={6 + i * 11} y={20 - height} width={8} height={height} rx={1.5} /><rect opacity={0.45} x={6 + i * 11} y={21.5} width={8} height={18 - height} rx={1.5} /></g>),
  progress: [44, 30, 50].map((width, i) => <g key={i}><rect opacity={0.25} x={7} y={6 + i * 11} width={50} height={6} rx={2} /><rect x={7} y={6 + i * 11} width={width} height={6} rx={2} /></g>),
  table: <><rect x={6} y={6} width={52} height={7} rx={1.5} />{[17, 24, 31].map((y) => <rect key={y} opacity={0.4} x={6} y={y} width={52} height={3.5} rx={1} />)}</>,
};
const HALF = <><rect x={4} y={10} width={26} height={20} rx={3} /><rect opacity={0.25} x={34} y={10} width={26} height={20} rx={3} /></>;
const WHOLE = <rect x={4} y={10} width={56} height={20} rx={3} />;

const Drawing = ({ children }: { children: ReactNode }) => <svg viewBox="0 0 64 40" className="h-10 w-16" fill="currentColor" aria-hidden>{children}</svg>;
/** A form that has no drawing yet looks like columns. */
export const FormDrawing = ({ form }: { form: string }) => <Drawing>{FORMS[form] ?? FORMS.column}</Drawing>;
export const WidthDrawing = ({ half }: { half: boolean }) => <Drawing>{half ? HALF : WHOLE}</Drawing>;
