import { Baby, Ban, CircleAlert, Download, ImagePlus, Sparkles, Square, Type, WandSparkles, X } from 'lucide-react';
import { useCallback, useRef, useState } from 'react';
import type { PicturesView } from '../../api/localai/internal/api';
import type { Drawing, Photo } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Checkbox } from '../../components/checkbox';
import { Dialog } from '../../components/dialog';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { TextArea } from '../../components/text-area';
import { useToast } from '../../components/toast';
import { cn, FOCUS } from '../../lib/class-names';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashion } from '../fashion/fashion-context';
import { LivePicture, Stages } from '../fashion/live-picture';
import { whyOf } from '../fashion/making-page';
import { Panel } from '../fashion/panel';
import { Fetched, Frame } from '../fashion/picture';
import { RamAdvice } from '../fashion/ram-advice';
import { Drawn } from './drawn';
import { MOST_WORDS } from './make-page';
import { OlderOrders } from './older-orders';
import { isUsable, PackNote, PackRoom } from './pack-note';
import { usePictures, usePicturesStore } from './pictures-context';
import { isWaiting, ordersOf } from './pictures-store';
import { useOrder } from './use-order';

const MOST_PHOTOS = 3;
const IDEAS = [t('picture.idea_background'), t('picture.idea_remove'), t('picture.idea_colour')];

type Props = { view: PicturesView; onBack: () => void; onWords: (drawing: Drawing) => void; onMake: () => void };

export function EditPage(props: Props) {
  const state = usePictures();
  const orders = ordersOf(state, 'edit');
  const shown = (orders.find(([one]) => one?.batch === state.shown.edit) ?? orders[0])?.[0];
  return state.result && shown ? <Result {...props} drawing={shown} /> : <Choose {...props} orders={orders} />;
}

function Choose({ view, onBack, onMake, orders }: Props & { orders: Drawing[][] }) {
  const store = usePicturesStore();
  const { change } = usePictures();
  const { busy, run } = useAction();
  const [asking, setAsking] = useState(false);
  const photos = view.photos ?? [];
  const { ordering, wrong, forgive, order } = useOrder((sure) => store.edit(true, sure), true);
  return (
    <Panel
      title={t('job.edit_image')}
      subtitle={t('picture.edit_subtitle')}
      onBack={onBack}
      say={ordering ? t('picture.reading') : undefined}
      buttons={<Button variant="primary" icon={WandSparkles} loading={ordering} disabled={!isUsable(view.edit) || !photos.length || !change.trim() || lettersOver(change, MOST_WORDS) > 0} onClick={() => (photos.every(({ made }) => made) ? order() : setAsking(true))}>{t('picture.edit')}</Button>}
    >
      <div className="grid grid-cols-2 items-start gap-4">
        <Card title={t('picture.photos')}>
          <div className="grid grid-cols-3 gap-2.5">
            {photos.map((photo, i) => <Chosen key={photo.id} photo={photo} n={i + 1} />)}
            {photos.length < MOST_PHOTOS && (
              <button type="button" disabled={busy} onClick={() => void run(store.addPhotos)} className={cn('flex aspect-square cursor-pointer flex-col items-center justify-center gap-1.5 rounded-xl border-[1.5px] border-dashed border-text-muted/60 text-[13px] font-medium text-text-secondary transition-colors hover:border-accent hover:text-text-primary disabled:opacity-60', FOCUS)}>
                <ImagePlus className="size-5 text-accent" aria-hidden />
                {t('picture.add_photo')}
              </button>
            )}
          </div>
          <p className="mt-2.5 text-caption text-text-muted">{t('picture.photos_hint')}</p>
        </Card>
        <div className="flex min-w-0 flex-col gap-3">
          <Card title={t('picture.change')}>
            <TextArea label={t('picture.change')} unseen rows={4} most={MOST_WORDS} placeholder={t(photos.length > 1 ? 'picture.join_example' : 'picture.change_example')} value={change} error={wrong} onChange={(words) => { forgive(); store.writeChange(words); }} />
            {photos.length < 2 && (
              <div className="mt-2.5 flex flex-wrap gap-2">
                {IDEAS.map((idea) => <Button key={idea} size="sm" onClick={() => store.writeChange(change.trim() ? `${change.trim()}, ${idea.toLowerCase()} ` : `${idea} `)}>{idea}</Button>)}
              </div>
            )}
          </Card>
          <PackNote work="edit" state={view.edit} locked={<>{t('picture.edit_locked_text')} {view.make.pack.id && view.make.fits && <span className="mt-2 block"><Button size="sm" onClick={onMake}>{t('picture.edit_locked_make')}</Button></span>}</>} />
          {view.edit.fits && <RamAdvice pack={view.edit.pack} />}
          <PackRoom work="edit" pack={view.edit.pack} />
        </div>
      </div>
      <OlderOrders work="edit" orders={orders} />
      {asking && <RightsDialog onClose={() => setAsking(false)} onYes={() => order()} />}
    </Panel>
  );
}

function Chosen({ photo: { id, name }, n }: { photo: Photo; n: number }) {
  const store = usePicturesStore();
  const { busy, run } = useAction();
  const read = useCallback(() => store.photo(id), [store, id]);
  return (
    <figure className="min-w-0">
      <Frame shape="aspect-square">
        <Fetched read={read} alt={name} />
        <span className="absolute left-1.5 top-1.5 grid h-5 min-w-5 place-items-center rounded-md bg-black/65 px-1 text-[12px] font-semibold text-white">{n}</span>
        <span className="absolute right-1.5 top-1.5 rounded-lg bg-surface-popover/90"><IconButton icon={X} size="sm" label={t('picture.remove_photo', { name })} disabled={busy} onClick={() => void run(() => store.removePhoto(id))} /></span>
      </Frame>
      <figcaption className="mt-1 truncate text-caption text-text-muted" title={name}>{name}</figcaption>
    </figure>
  );
}

/** The app cannot see who is in a photo, so the person has to say that it may be used. */
function RightsDialog({ onClose, onYes }: { onClose: () => void; onYes: () => void }) {
  const first = useRef<HTMLButtonElement>(null);
  const [mine, setMine] = useState(false);
  return (
    <Dialog
      title={t('picture.rights_title')}
      text={t('picture.rights_text')}
      first={first}
      onClose={onClose}
      footer={
        <>
          <Button ref={first} onClick={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" disabled={!mine} onClick={() => { onClose(); onYes(); }}>{t('picture.edit')}</Button>
        </>
      }
    >
      <ul className="flex flex-col gap-2.5 text-[13px] text-text-primary">
        {[{ icon: Ban, text: t('picture.rights_1') }, { icon: Baby, text: t('picture.rights_2') }, { icon: Sparkles, text: t('picture.rights_3') }].map(({ icon: Icon, text }) => (
          <li key={text} className="flex items-start gap-2.5"><Icon className="mt-0.5 size-4 shrink-0 text-accent" aria-hidden /><span className="min-w-0 flex-1">{text}</span></li>
        ))}
      </ul>
      <div className="text-text-primary"><Checkbox label={t('picture.rights_mine')} checked={mine} onChange={setMine} /></div>
    </Dialog>
  );
}

function Result({ onBack, onWords, drawing }: Props & { drawing: Drawing }) {
  const store = usePicturesStore();
  const now = useFashion((state) => state.now);
  const toast = useToast();
  const { busy, run } = useAction();
  const working = isWaiting(drawing);
  const done = drawing.state === 'done';
  const ratio = drawing.width / drawing.height;
  const inputs = Array.from({ length: drawing.inputs }, (_, i) => i + 1);
  const save = () =>
    void run(async () => {
      if (await store.save([drawing.id])) toast(t('picture.saved', { n: '1' }));
    });
  return (
    <Panel
      title={t('job.edit_image')}
      subtitle={t('picture.edit_subtitle')}
      onBack={onBack}
      say={working ? t('fashion.say_chat') : t('picture.say_original')}
      buttons={working ? (
        <Button icon={Square} disabled={busy} onClick={() => void run(() => store.stop('edit'))}>{t('fashion.stop')}</Button>
      ) : (
        <>
          <Button variant="ghost" onClick={store.choose}>{t(done ? 'picture.other_photo' : 'picture.back_to_photos')}</Button>
          {done && <Button icon={Type} onClick={() => onWords(drawing)}>{t('picture.words_add')}</Button>}
          {done && <Button icon={WandSparkles} disabled={busy} onClick={() => void run(() => store.editMore(drawing.id))}>{t('picture.edit_more')}</Button>}
          {done && <Button variant="primary" icon={Download} disabled={busy} onClick={save}>{t('picture.save_new')}</Button>}
        </>
      )}
    >
      {drawing.state === 'failed' && <Note tone="err" icon={CircleAlert} title={t('picture.edit_failed')}>{whyOf(drawing.code)}</Note>}
      {working && drawing.id === now.id && <Card><Stages now={now} work="draw" /></Card>}
      <div className="mx-auto grid w-full max-w-[860px] grid-cols-2 items-start gap-3.5">
        <figure className="min-w-0">
          {inputs.length > 1 ? (
            <div className="grid grid-cols-2 gap-2">{inputs.map((n) => <Frame key={n} shape="aspect-square"><Drawn drawing={drawing} n={n} alt={t('picture.photo_n', { n: String(n) })} /></Frame>)}</div>
          ) : (
            <Frame ratio={ratio}><Drawn drawing={drawing} n={1} alt={t('picture.original')} /></Frame>
          )}
          <figcaption className="mt-2 text-center text-caption text-text-muted">{inputs.length > 1 ? t('picture.originals', { n: String(inputs.length) }) : t('picture.original')}</figcaption>
        </figure>
        <figure className="min-w-0">
          <Frame ratio={ratio}>{done ? <Drawn drawing={drawing} /> : working && <LivePicture id={drawing.id} work="draw" />}</Frame>
          <figcaption className="mt-2 text-center text-caption text-text-muted">“{drawing.words}”</figcaption>
        </figure>
      </div>
    </Panel>
  );
}
