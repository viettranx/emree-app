import { WORDS } from './words';
import { Box, Curve, INK, Line, Words } from './ink';

/** Three figures over stacked columns. */
export function Sales() {
  const columns = [[24, 12, 8], [30, 16, 9], [26, 20, 12], [38, 18, 10], [34, 24, 14], [44, 22, 16], [40, 28, 12], [46, 26, 18]] as const;
  return (
    <>
      {WORDS['kinh-doanh'].figures.map(([name, value], i) => (
        <g key={name}><Words x={18 + i * 108} y={25} fill={INK.quiet}>{name}</Words><Words x={18 + i * 108} y={47} size={18} bold>{value}</Words></g>
      ))}
      <Line from={[18, 156]} to={[322, 156]} />
      {columns.map(([a, b, c], i) => {
        const x = 22 + i * 38.5;
        return <g key={i}><Box x={x} y={156 - a} w={24} h={a} fill={INK.accent} /><Box x={x} y={154.5 - a - b} w={24} h={b} fill={INK.blue} /><Box x={x} y={153 - a - b - c} w={24} h={c} fill={INK.warn} /></g>;
      })}
    </>
  );
}

/** Debts by age, darker when older. */
export function Debts() {
  const bars = [[92, INK.quiet, 0.6], [68, INK.bad, 0.4], [49, INK.bad, 0.6], [33, INK.bad, 0.8], [45, INK.bad, 1]] as const;
  return (
    <>
      {bars.map(([height, fill, opacity], i) => {
        const x = 14 + i * 63;
        const [age, sum] = WORDS['cong-no'].ages[i] ?? [];
        return <g key={i}><Box x={x + 6} y={138 - height} w={48} h={height} fill={fill} opacity={opacity} /><Words x={x + 30} y={157} fill={INK.quiet} anchor="middle">{age}</Words><Words x={x + 30} y={131 - height} bold anchor="middle">{sum}</Words></g>;
      })}
      <Line from={[18, 138]} to={[322, 138]} />
    </>
  );
}

/** Money in, out by kind, and what is left. */
export function Cash() {
  const steps = [[0, 112, INK.good, '+'], [0, 50, INK.bad, '−'], [50, 28, INK.bad, '−'], [78, 14, INK.bad, '−'], [92, 20, INK.accent, '=']] as const;
  return (
    <>
      {steps.map(([top, height, fill, sign], i) => {
        const x = 20 + i * 64;
        const y = 30 + top;
        const next = i ? y + height : y;
        return (
          <g key={i}>
            <Box x={x} y={y} w={44} h={height} fill={fill} />
            {i < 4 && <Line from={[x + 44, next]} to={[x + 64, next]} stroke={INK.quiet} dash="3 3" />}
            <Words x={x + 22} y={160} fill={INK.quiet} anchor="middle">{WORDS['tai-chinh'].steps[i]}</Words>
            <Words x={x + 22} y={y - 6} size={15} bold fill={fill} anchor="middle">{sign}</Words>
          </g>
        );
      })}
      <Line from={[18, 142.5]} to={[322, 142.5]} />
    </>
  );
}

/** The plan is marked on every bar. */
export function Budget() {
  return [0.86, 1, 1.16, 0.62].map((part, i) => {
    const y = 20 + i * 37;
    const over = part > 1;
    return (
      <g key={i}>
        <Words x={18} y={y + 13}>{WORDS['ngan-sach'].rows[i]}</Words>
        <Box x={104} y={y} w={150} h={17} fill={INK.empty} />
        <Box x={104} y={y} w={150 * part} h={17} fill={over ? INK.bad : INK.blue} />
        <Line from={[254, y - 5]} to={[254, y + 22]} stroke={INK.text} width={2.5} />
        <Words x={324} y={y + 13} bold fill={over ? INK.bad : INK.text} anchor="end">{Math.round(part * 100)}%</Words>
      </g>
    );
  });
}

/** Two panels over one line of time. */
export function Ads() {
  const { spent, each } = WORDS['quang-cao'];
  const dots: [number, number][] = [[33, 130], [135, 140], [237, 149], [305, 154]];
  return (
    <>
      <Words x={18} y={24} fill={INK.quiet}>{spent}</Words>
      {[22, 26, 24, 32, 38, 36, 46, 44, 52].map((height, i) => <Box key={i} x={22 + i * 34} y={94 - height} w={22} h={height} fill={INK.accent} />)}
      <Line from={[18, 94]} to={[322, 94]} />
      <Words x={18} y={116} fill={INK.quiet}>{each}</Words>
      <Curve points={[[33, 130], [67, 136], [101, 128], [135, 140], [169, 143], [203, 137], [237, 149], [271, 147], [305, 154]]} stroke={INK.blue} />
      {dots.map(([x, y]) => <circle key={x} cx={x} cy={y} r={4} fill={INK.blue} stroke={INK.paper} strokeWidth={2} />)}
    </>
  );
}
