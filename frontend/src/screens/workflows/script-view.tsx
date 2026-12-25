import { CircleHelp } from 'lucide-react';
import { useState } from 'react';
import { Doubt } from '../../api/localai/internal/workflows/transcribe';
import { Button } from '../../components/button';
import { StateIcon } from '../../components/state-icon';
import { t } from '../../lib/translate';
import { Choices } from './editor/small-inputs';
import { formatPlace, tellDoubt } from '../transcribe/recording-text';
import { readLines, type SaidLine } from './value-parts';

const STEP = 60;

const isDoubt = (value: string): value is Doubt => Object.values<string>(Doubt).includes(value);

/** What was said, with the lines the machine was unsure of and the words that were corrected afterwards. */
export function ScriptView({ data }: { data: unknown }) {
  const [most, setMost] = useState(STEP);
  const [which, setWhich] = useState('all');
  const lines = readLines(data);
  const doubts = lines.filter((line) => line.doubt);
  const mended = lines.filter((line) => line.heard !== undefined && line.heard !== line.text);
  const shown = which === 'doubt' ? doubts : which === 'heard' ? mended : lines;
  const options = [
    { id: 'all', title_vi: t('transcript.all') },
    ...(doubts.length ? [{ id: 'doubt', title_vi: t('transcript.doubts', { n: String(doubts.length) }) }] : []),
    ...(mended.length ? [{ id: 'heard', title_vi: t('flow.mended', { n: String(mended.length) }) }] : []),
  ];
  return (
    <div className="flex flex-col gap-3">
      {options.length > 1 && <Choices label={t('transcript.which')} options={options} value={which} onChange={setWhich} />}
      <ul className="flex flex-col gap-2">{shown.slice(0, most).map((line, i) => <Line key={`${line.start_ms}-${i}`} line={line} />)}</ul>
      {shown.length > most && <Button className="self-start" size="sm" variant="ghost" onClick={() => setMost(most + STEP * 4)}>{t('flow.see_more', { n: String(shown.length - most) })}</Button>}
    </div>
  );
}

function Line({ line: { start_ms, text, heard, doubt } }: { line: SaidLine }) {
  return (
    <li className="flex items-start gap-3 text-[13.5px] leading-6">
      <span className="w-14 shrink-0 text-right text-caption leading-6 tabular-nums text-text-muted">{formatPlace(start_ms)}</span>
      <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        {text || <span className="text-text-muted">{t('transcript.removed_line')}</span>}
        {heard !== undefined && heard !== text && <span className="block text-caption text-text-muted">{t('flow.heard', { text: heard })}</span>}
      </div>
      {doubt && isDoubt(doubt) && <StateIcon icon={CircleHelp} tone="slow" label={tellDoubt(doubt)} />}
    </li>
  );
}
