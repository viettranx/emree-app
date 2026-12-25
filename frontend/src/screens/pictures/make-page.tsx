import { CircleAlert, Download, Image, ImagePlus, Languages, RefreshCw, RotateCcw, Square, Type, WandSparkles } from 'lucide-react';
import type { PicturesView } from '../../api/localai/internal/api';
import type { Drawing } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Empty } from '../../components/empty';
import { Fold } from '../../components/fold';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { Segmented } from '../../components/segmented';
import { TextArea } from '../../components/text-area';
import { useToast } from '../../components/toast';
import { cn } from '../../lib/class-names';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashion } from '../fashion/fashion-context';
import { LivePicture, Stages } from '../fashion/live-picture';
import { whyOf } from '../fashion/making-page';
import { Panel } from '../fashion/panel';
import { Frame } from '../fashion/picture';
import { Drawn } from './drawn';
import { OlderOrders } from './older-orders';
import { isUsable, PackNote, PackRoom } from './pack-note';
import { usePictures, usePicturesStore } from './pictures-context';
import { isWaiting, ordersOf, type Shape } from './pictures-store';
import { useOrder } from './use-order';
import { Field } from './words-page';

export const MOST_WORDS = 1000;
const SHAPES = [{ value: 'square', label: t('picture.shape_square') }, { value: 'tall', label: t('picture.shape_tall') }, { value: 'wide', label: t('picture.shape_wide') }] as const;
const COUNTS = [{ value: '1', label: '1' }, { value: '2', label: '2' }, { value: '4', label: '4' }] as const;

type Props = { view: PicturesView; onBack: () => void; /** Leads to the page that puts words on a picture. */ onWords: (drawing: Drawing) => void; /** Leads to the page for changes, with this picture. */ onEdit: () => void };

export function MakePage({ view, onBack, onWords, onEdit }: Props) {
  const store = usePicturesStore();
  const state = usePictures();
  const now = useFashion((fashion) => fashion.now);
  const toast = useToast();
  const { busy, run } = useAction();
  const { order } = state;
  const orders = ordersOf(state, 'make');
  const shown = orders.find(([one]) => one?.batch === state.shown.make) ?? orders[0] ?? [];
  const working = shown.some(isWaiting);
  const done = shown.filter((one) => one.state === 'done');
  const failed = shown.find((one) => one.state === 'failed');
  const usable = isUsable(view.make);
  const same = !!shown[0] && order.words.trim() === shown[0].words;
  // The English of other words says nothing about these.
  const { ordering, wrong, forgive, order: send } = useOrder(async (sure) => {
    await store.draw({ ...order, english: same ? order.english : '', sure });
    if (sure) store.write({ sure });
  });
  const draw = () => send(order.sure);
  const save = (ids: string[]) =>
    void run(async () => {
      const n = await store.save(ids);
      if (n) toast(t('picture.saved', { n: String(n) }));
    });
  const again = same && done.length > 0;
  return (
    <Panel
      title={t('job.make_image')}
      subtitle={t('picture.subtitle')}
      onBack={onBack}
      say={ordering ? t('picture.reading') : working ? t('fashion.say_chat') : done.length ? t('picture.say_done') : ''}
      buttons={working ? (
        <Button icon={Square} disabled={busy} onClick={() => void run(() => store.stop('make'))}>{t('fashion.stop')}</Button>
      ) : (
        <>
          <Button variant={again ? undefined : 'primary'} icon={again ? RefreshCw : ImagePlus} loading={ordering} disabled={!usable || !order.words.trim() || lettersOver(order.words, MOST_WORDS) > 0} onClick={draw}>{t(again ? 'picture.again' : 'picture.make')}</Button>
          {again && <Button variant="primary" icon={Download} disabled={busy} onClick={() => save(done.map(({ id }) => id))}>{done.length > 1 ? t('picture.save_all', { n: String(done.length) }) : t('picture.save')}</Button>}
        </>
      )}
    >
      <div className="grid grid-cols-[320px_minmax(0,1fr)] items-start gap-4">
        <div className="flex min-w-0 flex-col gap-3">
          <Card title={t('picture.what')}>
            <TextArea label={t('picture.what')} unseen rows={5} most={MOST_WORDS} placeholder={t('picture.what_example')} value={order.words} error={wrong} onChange={(words) => { forgive(); store.write({ words, sure: false }); }} />
          </Card>
          <Card>
            <div className="flex min-w-0 flex-col gap-4">
              <Field label={t('picture.shape')}><Segmented label={t('picture.shape')} options={SHAPES} value={order.shape as Shape} onChange={(shape) => store.write({ shape })} /></Field>
              <Field label={t('picture.count')}><Segmented label={t('picture.count')} options={COUNTS} value={String(order.count) as '1' | '2' | '4'} onChange={(count) => store.write({ count: Number(count) })} /></Field>
            </div>
          </Card>
          <PackRoom work="make" pack={view.make.pack} />
        </div>
        <div className="flex min-w-0 flex-col gap-3">
          <PackNote work="make" state={view.make} locked={t('picture.make_locked_text')} />
          {failed && !working && (
            <Note tone="err" icon={CircleAlert} title={t('picture.make_failed')} action={usable && <Button size="sm" icon={RotateCcw} disabled={ordering} onClick={draw}>{t('common.retry')}</Button>}>{whyOf(failed.code)}</Note>
          )}
          {working && (
            <Card>
              <div className="flex flex-col gap-3">
                <b className="font-semibold" role="status">{t('picture.making', { n: String(done.length + 1), total: String(shown.length) })}</b>
                {shown.some(({ id }) => id === now.id) && <Stages now={now} work="draw" />}
              </div>
            </Card>
          )}
          {shown.length > 0 && (working || done.length > 0) ? (
            <div className={cn('grid gap-3', shown.length > 1 ? 'max-w-[600px] grid-cols-2' : 'max-w-[480px]')}>
              {shown.filter((one) => working || one.state === 'done').map((one) => (
                <div key={one.id} className="min-w-0">
                  <Frame ratio={one.width / one.height}>
                    {one.state === 'done' ? <Drawn drawing={one} /> : isWaiting(one) && <LivePicture id={one.id} work="draw" />}
                  </Frame>
                  {one.state === 'done' && (
                    <div className="mt-1.5 flex items-center gap-1">
                      <IconButton size="sm" icon={Download} label={t('picture.save')} disabled={busy} onClick={() => save([one.id])} />
                      <IconButton size="sm" icon={Type} label={t('picture.words_add')} onClick={() => onWords(one)} />
                      {view.edit.pack.id && <IconButton size="sm" icon={WandSparkles} label={t('picture.edit_this')} disabled={busy} onClick={() => void run(() => store.editMore(one.id)).then((ok) => ok && onEdit())} />}
                    </div>
                  )}
                </div>
              ))}
            </div>
          ) : !failed && <Empty icon={Image} title={t('picture.empty')} text={t('picture.empty_text')} />}
          {same && !working && shown[0]?.english && (
            <Fold title={t('picture.english')} icon={Languages}>
              <TextArea label={t('picture.english_label')} hint={t('picture.english_hint')} rows={4} most={2 * MOST_WORDS} value={order.english} onChange={(english) => store.write({ english, sure: false })} />
            </Fold>
          )}
          <OlderOrders work="make" orders={orders.filter((all) => all !== shown)} />
        </div>
      </div>
    </Panel>
  );
}
