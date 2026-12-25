import { Download } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { Drawing } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Segmented } from '../../components/segmented';
import { Slider } from '../../components/slider';
import { TextArea } from '../../components/text-area';
import { useToast } from '../../components/toast';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { Panel } from '../fashion/panel';
import { Fetched, Frame } from '../fashion/picture';
import { usePicturesStore } from './pictures-context';
import { LARGEST, putWords, SMALLEST, type Box, type Words } from './put-words';
import { WordsBox } from './words-box';

const MOST = 120;
const PLACES = [{ value: 'top', label: t('picture.words_top') }, { value: 'middle', label: t('picture.words_middle') }, { value: 'bottom', label: t('picture.words_bottom') }] as const;
type Place = (typeof PLACES)[number]['value'];
const EDGE = 0.08;
const PLATES = [{ value: 'light', label: t('picture.words_light') }, { value: 'dark', label: t('picture.words_dark') }, { value: 'none', label: t('picture.words_none') }] as const;

/** Words on a finished picture. What is on the canvas here is what gets saved. */
export function WordsPage({ drawing, title, onBack }: { drawing: Drawing; title: string; onBack: () => void }) {
  const store = usePicturesStore();
  const toast = useToast();
  const { busy, run } = useAction();
  const canvas = useRef<HTMLCanvasElement>(null);
  const [own, setOwn] = useState<Words>({ text: '', x: 0.5, y: 0.5, size: 0.065, wide: 0.84, turn: 0, plate: 'light' });
  const [place, setPlace] = useState<Place | undefined>('top'); // until the person moves the words
  const [box, setBox] = useState<Box | null>(null);
  const high = box?.high ?? 0.12;
  const y = place ? { top: EDGE + high / 2, middle: 0.5, bottom: 1 - EDGE - high / 2 }[place] : own.y;
  const words = useMemo(() => ({ ...own, y }), [own, y]);
  const change = (more: Partial<Words>) => setOwn((now) => ({ ...now, ...more }));
  const move = (more: Partial<Words>) => {
    setPlace(undefined);
    change({ y, ...more });
  };
  const put = (to: Place) => {
    setPlace(to);
    change({ x: 0.5, turn: 0 });
  };
  const read = useCallback(() => store.picture(drawing.id), [store, drawing.id]);
  useEffect(() => {
    const page = canvas.current;
    if (!page) return;
    const font = getComputedStyle(page).fontFamily;
    let here = true;
    const draw = () => here && setBox(putWords(page, words, font));
    draw();
    void document.fonts?.load(`700 40px ${font}`, words.text || 'A').then(draw); // the first words may come before their letters
    return () => void (here = false);
  }, [words]);
  const save = () =>
    void run(async () => {
      const over = canvas.current?.toDataURL('image/png').split(',')[1] ?? '';
      if (await store.save([drawing.id], over)) toast(t('picture.saved', { n: '1' }));
    });
  return (
    <Panel
      title={title}
      subtitle={t('picture.subtitle')}
      onBack={onBack}
      say={t('picture.words_say')}
      buttons={
        <>
          <Button onClick={onBack}>{t('picture.words_drop')}</Button>
          <Button variant="primary" icon={Download} disabled={busy || !words.text.trim() || lettersOver(words.text, MOST) > 0} onClick={save}>{t('picture.save')}</Button>
        </>
      }
    >
      <div className="grid grid-cols-[minmax(0,1fr)_300px] items-start gap-4">
        <div className="relative mx-auto w-full max-w-[480px] select-none">
          <Frame ratio={drawing.width / drawing.height}>
            <Fetched read={read} alt={drawing.words} />
            <canvas ref={canvas} width={drawing.width} height={drawing.height} role="img" aria-label={words.text} className="absolute inset-0 size-full" />
          </Frame>
          {box && <div data-picture className="pointer-events-none absolute inset-px *:pointer-events-auto"><WordsBox words={words} box={box} onChange={move} /></div>}
        </div>
        <Card title={t('picture.words')}>
          <div className="flex min-w-0 flex-col gap-4">
            <TextArea label={t('picture.words_text')} hint={t('picture.words_hint')} rows={2} most={MOST} placeholder={t('picture.words_example')} value={words.text} onChange={(text) => change({ text })} />
            <Field label={t('picture.words_place')}><Segmented label={t('picture.words_place')} options={PLACES} value={place} onChange={put} /></Field>
            <Slider label={t('picture.words_size')} least={SMALLEST * 100} most={LARGEST * 100} step={0.5} unit="%" value={Math.round(words.size * 200) / 2} onChange={(size) => change({ size: size / 100 })} />
            <Slider label={t('picture.words_turn')} least={-180} most={180} step={1} unit="°" value={words.turn} onChange={(turn) => move({ turn })} />
            <Field label={t('picture.words_plate')}><Segmented label={t('picture.words_plate')} options={PLATES} value={words.plate} onChange={(plate) => change({ plate })} /></Field>
          </div>
        </Card>
      </div>
    </Panel>
  );
}

export const Field = ({ label, children }: { label: string; children: React.ReactNode }) => (
  <div className="min-w-0">
    <p className="mb-1.5 text-[13px] font-medium text-text-secondary" aria-hidden>{label}</p>
    {children}
  </div>
);
