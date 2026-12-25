import { WORDS } from './words';
import { Box, INK, Line, Tick, Words } from './ink';

/** Buyers who came back and new ones. */
export function Customers() {
  const { kinds, names } = WORDS['khach-hang'];
  const round = 276.5;
  return (
    <>
      <g transform="rotate(-90 70 90)" fill="none" strokeWidth={20}>
        <circle cx={70} cy={90} r={44} stroke={INK.blue} strokeDasharray={`${0.64 * round - 3} ${round}`} />
        <circle cx={70} cy={90} r={44} stroke={INK.warn} strokeDasharray={`${0.36 * round - 3} ${round}`} strokeDashoffset={-0.64 * round} />
      </g>
      <Words x={70} y={96} size={18} bold anchor="middle">186</Words>
      <Box x={18} y={14} w={10} h={10} fill={INK.blue} /><Words x={33} y={24}>{kinds[0]}</Words>
      <Box x={136} y={14} w={10} h={10} fill={INK.warn} /><Words x={151} y={24}>{kinds[1]}</Words>
      {names.map((name, i) => {
        const y = 56 + i * 36;
        return (
          <g key={name}>
            <circle cx={150} cy={y} r={10} fill={INK.blue} opacity={0.22} /><circle cx={150} cy={y - 2.5} r={3.4} fill={INK.blue} />
            <path d={`M144 ${y + 6.5}c1-4.5 11-4.5 12 0`} fill={INK.blue} />
            <Words x={168} y={y + 4.5}>{name}</Words>
            <Box x={242} y={y - 5} w={[74, 52, 38][i] ?? 0} h={10} fill={INK.blue} />
          </g>
        );
      })}
    </>
  );
}

/** Tasks that are done, under way and late. */
export function Work() {
  const states = [[true, INK.goodText], [false, INK.bad], [false, INK.warnText], [true, INK.goodText]] as const;
  return (
    <>
      <Box x={18} y={18} w={168} h={12} fill={INK.good} /><Box x={189} y={18} w={84} h={12} fill={INK.warn} /><Box x={276} y={18} w={46} h={12} fill={INK.bad} />
      {states.map(([done, fill], i) => {
        const y = 45 + i * 30;
        const [task, state] = WORDS['cong-viec'].tasks[i] ?? [];
        return <g key={i}><Tick x={18} y={y} on={done} /><Words x={43} y={y + 12}>{task}</Words><Words x={322} y={y + 12} bold fill={fill} anchor="end">{state}</Words>{i < 3 && <Line from={[18, y + 22]} to={[322, y + 22]} />}</g>;
      })}
    </>
  );
}

/** People against days. */
export function Attendance() {
  const cell = (row: number, column: number) => {
    const kind = (row * 5 + column * 7) % 23;
    const fill = column % 6 === 5 ? INK.empty : kind === 3 ? INK.bad : kind === 9 ? INK.warn : INK.good;
    const x = 64 + column * 21.5;
    const y = 18 + row * 28.5;
    return (
      <g key={column} stroke={INK.paper} strokeWidth={2} strokeLinecap="round" fill="none">
        <rect x={x} y={y} width={18} height={20} rx={4} stroke="none" fill={fill} opacity={fill === INK.good ? 0.35 + ((row + column) % 3) * 0.28 : 1} />
        {fill === INK.bad && <path d={`m${x + 5} ${y + 6} 8 8m0-8-8 8`} />}
        {fill === INK.warn && <path d={`M${x + 9} ${y + 5}v5.5l3 2`} />}
      </g>
    );
  };
  return WORDS['cham-cong-luong'].names.map((name, row) => <g key={name}><Words x={18} y={32 + row * 28.5}>{name}</Words>{Array.from({ length: 12 }, (_, column) => cell(row, column))}</g>);
}

/** Minutes: lines, decisions and tasks. */
export function Minutes() {
  const { title, decided, todo, tasks } = WORDS['bien-ban-hop'];
  return (
    <>
      <Words x={18} y={27} bold>{title}</Words>
      {[286, 236].map((width, i) => <Box key={width} x={18} y={39 + i * 12} w={width} h={5} fill={INK.line} />)}
      <Words x={18} y={84} fill={INK.quiet}>{decided}</Words>
      {[104, 88, 112].map((width, i) => <g key={width}><Box x={18} y={97 + i * 17} w={6} h={6} fill={INK.good} /><Box x={32} y={97.5 + i * 17} w={width} h={5} fill={INK.line} /></g>)}
      <Words x={180} y={84} fill={INK.quiet}>{todo}</Words>
      {tasks.map((task, i) => <g key={task}><Tick x={180} y={94 + i * 24} on={i === 0} /><Words x={204} y={106 + i * 24}>{task}</Words></g>)}
    </>
  );
}
