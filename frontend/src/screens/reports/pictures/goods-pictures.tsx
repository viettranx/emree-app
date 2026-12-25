import { WORDS } from './words';
import { Box, Curve, INK, Line, Words } from './ink';

/** A ranking with the groups A, B and C. */
export function Products() {
  const bars = [[158, 'A'], [126, 'A'], [74, 'B'], [48, 'B'], [22, 'C']] as const;
  return bars.map(([width, group], i) => {
    const y = 14 + i * 31;
    return (
      <g key={i}>
        <Words x={18} y={y + 13}>{WORDS['san-pham'].rows[i]}</Words>
        <Box x={102} y={y + 2} w={width} h={14} fill={INK.accent} opacity={{ A: 1, B: 0.6, C: 0.32 }[group]} />
        <rect x={298} y={y - 1} width={21} height={21} rx={6} fill={group === 'A' ? INK.accent : 'none'} stroke={group === 'C' ? INK.quiet : INK.accent} strokeWidth={1.5} />
        <Words x={308.5} y={y + 14} bold anchor="middle" fill={{ A: 'var(--color-on-accent)', B: INK.accent, C: INK.quiet }[group]}>{group}</Words>
      </g>
    );
  });
}

/** How full each shelf is, with a line for the lowest level. */
export function Stock() {
  const height = 108;
  return (
    <>
      {[0.82, 0.58, 0.92, 0.14, 0.4].map((full, i) => {
        const x = 26 + i * 62;
        const low = full < 0.3;
        return (
          <g key={i}>
            <Box x={x} y={22} w={40} h={height} rx={5} fill={INK.empty} />
            <Box x={x} y={22 + height * (1 - full)} w={40} h={height * full} fill={low ? INK.bad : INK.good} />
            {low && <g fill="none" stroke={INK.bad} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round"><path d={`M${x + 20} 62l11 19h-22z`} /><path d={`M${x + 20} 69v5M${x + 20} 77.5v.1`} /></g>}
            <Words x={x + 20} y={152} bold={low} fill={low ? INK.bad : INK.text} anchor="middle">{WORDS['ton-kho'].rows[i]}</Words>
          </g>
        );
      })}
      <Line from={[18, 101]} to={[322, 101]} stroke={INK.text} width={1.5} dash="5 4" />
    </>
  );
}

/** Any table becomes charts. */
export function AnyTable() {
  return (
    <>
      <rect x={18} y={26} width={118} height={120} rx={6} fill="none" stroke={INK.quiet} />
      <path d="M18 32a6 6 0 0 1 6-6h106a6 6 0 0 1 6 6v18H18z" fill={INK.good} opacity={0.28} />
      {[50, 74, 98, 122].map((y) => <Line key={y} from={[18, y]} to={[136, y]} />)}
      {[57, 97].map((x) => <Line key={x} from={[x, 26]} to={[x, 146]} />)}
      {[24, 64, 104].flatMap((x) => [59, 83, 107, 131].map((y, i) => <Box key={`${x}-${y}`} x={x} y={y} w={25 - ((i * 5) % 11)} h={5} fill={INK.quiet} opacity={0.55} />))}
      <path d="M150 86h30m-9-9 9 9-9 9" fill="none" stroke={INK.accent} strokeWidth={2.5} strokeLinecap="round" strokeLinejoin="round" />
      <Curve points={[[198, 62], [220, 48], [242, 54], [266, 34], [290, 40], [320, 24]]} stroke={INK.accent} />
      {[26, 44, 34, 56, 48].map((height, i) => <Box key={i} x={198 + i * 26} y={146 - height} w={18} h={height} fill={i === 3 ? INK.accent : INK.blue} />)}
      <Line from={[194, 146]} to={[326, 146]} />
    </>
  );
}
