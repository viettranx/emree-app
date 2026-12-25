import { Camera, Check, Clapperboard, Clock, Copy, Download, Plus, Square, VolumeX } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import type { FashionView } from '../../api/localai/internal/api';
import type { Look } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { FFmpegCard } from '../../components/ffmpeg-card';
import { RadioGroup } from '../../components/radio-group';
import { TextArea } from '../../components/text-area';
import { useToast } from '../../components/toast';
import { cn, FOCUS } from '../../lib/class-names';
import { useCopyText } from '../../lib/copy-text';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { ClipsPage, SaveCard } from './clips-page';
import { useFashionStore } from './fashion-context';
import { isWaiting, type FashionPage } from './fashion-store';
import { Panel } from './panel';
import { Frame, Picture } from './picture';

/** The names that internal/fashion/recipe.go knows. */
const MOTIONS = [
  { value: 'stand', label: 'fashion.motion_stand' },
  { value: 'turn', label: 'fashion.motion_turn' },
  { value: 'own', label: 'fashion.motion_own' },
] as const;
type Motion = (typeof MOTIONS)[number]['value'];
const MOST = 200;

type Props = { view: FashionView; page: FashionPage; header: ReactNode; onBack: () => void };

/** The last step: approved pictures begin to move. */
export function FilmStep({ view, page, header, onBack }: Props) {
  const store = useFashionStore();
  const toast = useToast();
  const copy = useCopyText();
  const { busy, run } = useAction();
  const approved = (view.looks ?? []).filter((look) => look.approved);
  const clips = view.clips ?? [];
  const done = clips.filter(({ state }) => state === 'done');
  const working = clips.some(isWaiting);
  const good = done.filter(({ old }) => !old).length;
  const [chosen, setChosen] = useState(() => approved.filter(({ id }) => !clips.some((clip) => clip.look === id)).map(({ id }) => id));
  const [motion, setMotion] = useState<Motion>('stand');
  const [words, setWords] = useState('');
  // Clips from an earlier time are not part of what is waited for now.
  const [earlier] = useState(() => done.map(({ id }) => id));
  const [parts, setParts] = useState({ pictures: true, clips: true, joined: false });

  if (page === 'film' || !clips.length) {
    const picked = approved.filter(({ id }) => chosen.includes(id)).map(({ id }) => id); // one may have lost its approval
    const wordless = motion === 'own' && (!words.trim() || lettersOver(words, MOST) > 0);
    return (
      <Panel
        onBack={onBack}
        steps={header}
        say={t(picked.length ? 'fashion.film_say' : 'fashion.film_none')}
        buttons={
          <>
            {clips.length > 0 && <Button onClick={() => store.go(working ? 'filming' : 'watch')}>{t('fashion.film_watch')}</Button>}
            <Button variant="primary" icon={Clapperboard} loading={busy} disabled={busy || !picked.length || wordless} onClick={() => void run(() => store.film(picked, motion, words))}>
              {picked.length ? t('fashion.film_go', { n: String(picked.length) }) : t('fashion.film_go_none')}
            </Button>
          </>
        }
      >
        <div className="grid grid-cols-[minmax(0,1fr)_270px] items-start gap-4">
          <Card title={t('fashion.film_pick')}>
            <div className="grid grid-cols-3 gap-3.5">
              {approved.map((look) => <Choice key={look.id} look={look} on={chosen.includes(look.id)} onChange={(on) => setChosen(on ? [...chosen, look.id] : chosen.filter((id) => id !== look.id))} />)}
            </div>
            <p className="mt-3 text-[13px] text-text-secondary">{t('fashion.film_only')}</p>
          </Card>
          <Card title={t('fashion.film_how')}>
            <RadioGroup
              label={t('fashion.film_how')}
              value={motion}
              onChange={setMotion}
              className="flex flex-col"
              optionClass="flex items-start gap-2.5 rounded-lg py-1.5 text-left text-body"
              options={MOTIONS.map(({ value, label }) => ({
                value,
                content: (
                  <>
                    <span className="mt-px grid size-[18px] shrink-0 place-items-center rounded-full border-[1.5px] border-text-muted bg-surface-primary group-aria-checked:border-accent" aria-hidden>
                      <span className="size-2.5 rounded-full group-aria-checked:bg-accent" />
                    </span>
                    <span className="min-w-0 flex-1">{t(label)}</span>
                  </>
                ),
              }))}
            />
            {motion === 'own' && <div className="mt-1.5"><TextArea label={t('fashion.motion_words')} unseen rows={3} value={words} onChange={setWords} most={MOST} hint={t('fashion.motion_hint')} placeholder={t('fashion.motion_example')} /></div>}
            <ul className="mt-3 flex flex-col gap-2 border-t border-border pt-3 text-[13px] text-text-secondary">
              {([[Clock, 'fashion.film_length'], [VolumeX, 'fashion.film_silent'], [Camera, 'fashion.film_still']] as const).map(([Icon, key]) => (
                <li key={key} className="flex items-start gap-2"><Icon className="mt-0.5 size-3.5 shrink-0 text-text-muted" aria-hidden />{t(key)}</li>
              ))}
            </ul>
          </Card>
        </div>
      </Panel>
    );
  }

  const shown = clips.filter(({ id }) => !earlier.includes(id));
  if (page === 'filming' && shown.length) { // stopped before the first one was made: there are only the earlier ones to watch
    return (
      <Panel
        onBack={onBack}
        steps={header}
        say={working ? t('fashion.film_say_chat') : t('fashion.film_made', { n: String(shown.filter(({ state }) => state === 'done').length), total: String(shown.length) })}
        buttons={
          working
            ? <Button icon={Square} disabled={busy} onClick={() => void run(store.stop)}>{t('fashion.stop')}</Button>
            : <Button variant="primary" onClick={() => store.go('watch')}>{t('fashion.film_watch')}</Button>
        }
      >
        <ClipsPage clips={shown} live />
      </Panel>
    );
  }

  const joined = parts.joined && good > 1;
  const nothing = !(parts.pictures && approved.length) && !(parts.clips && good) && !joined;
  const save = () =>
    void run(async () => {
      const n = await store.save({ ...parts, joined });
      if (n) toast(t('fashion.saved_all', { n: String(n) }));
    });
  return (
    <Panel
      onBack={onBack}
      steps={header}
      say={t('fashion.save_say')}
      buttons={
        <>
          <Button icon={Copy} onClick={() => void copy(t('fashion.product_note'))}>{t('fashion.copy_note')}</Button>
          <Button icon={Plus} disabled={!approved.length} onClick={() => store.go('film')}>{t('fashion.film_more')}</Button>
          <Button variant="primary" icon={Download} loading={busy} disabled={nothing} onClick={save}>{t('fashion.save_all')}</Button>
        </>
      }
    >
      {joined && <FFmpegCard onReady={() => {}} />}
      <div className="grid grid-cols-[minmax(0,1fr)_270px] items-start gap-4">
        <ClipsPage clips={clips} />
        <SaveCard pictures={approved.length} clips={good} parts={parts} onChange={setParts} />
      </div>
    </Panel>
  );
}

function Choice({ look, on, onChange }: { look: Look; on: boolean; onChange: (on: boolean) => void }) {
  return (
    <button type="button" role="checkbox" aria-checked={on} aria-label={look.name} onClick={() => onChange(!on)} className={cn('min-w-0 cursor-pointer rounded-xl text-left', FOCUS)}>
      <Frame className={on ? 'border-accent ring-1 ring-accent' : ''}>
        <Picture kind="picture" id={look.id} version={look.picture} alt="" />
        <span className={cn('absolute right-2 top-2 grid size-6 place-items-center rounded-full', on ? 'bg-accent-fill text-on-accent' : 'border-[1.5px] border-text-muted bg-surface-primary/80 text-transparent')}>
          <Check className="size-3.5" aria-hidden />
        </span>
      </Frame>
      <span className="mt-1.5 block truncate text-[13px] font-medium" title={look.name}>{look.name}</span>
    </button>
  );
}
