import { Download, ImagePlus, Info, Trash2, X } from 'lucide-react';
import type { FashionView } from '../../api/localai/internal/api';
import type { Look, Place } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { useConfirm } from '../../components/confirm-dialog';
import { IconButton } from '../../components/icon-button';
import { Pill } from '../../components/pill';
import { Select } from '../../components/select';
import { cn, FOCUS } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashionStore } from './fashion-context';
import { onDisk } from './fashion-store';
import { AIMark, Frame, Picture, TALL } from './picture';

const WIDE = 'aspect-[4/3]';
const NAMES: Record<string, string> = { cafe: t('fashion.place_cafe'), park: t('fashion.place_park') };
export const placeName = ({ id, name }: Place) => NAMES[id] ?? name;

export function PickPage({ view }: { view: FashionView }) {
  const store = useFashionStore();
  const { busy, run } = useAction();
  const confirm = useConfirm();
  const looks = view.looks ?? [];
  const removePack = async () => {
    const yes = await confirm({ title: t('fashion.pack_remove_title'), text: t('fashion.pack_remove_text', { size: formatBytes(onDisk(view.pack)) }), confirmLabel: t('fashion.pack_remove'), danger: true });
    if (yes) await run(store.removePack);
  };
  const places = view.places ?? [];
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_230px] items-start gap-4">
      <div className="flex min-w-0 flex-col gap-4">
        <Card title={t('fashion.outfits')}>
          <div className="grid grid-cols-4 gap-3">
            {looks.map((look) => <Outfit key={look.id} look={look} places={places} />)}
            <Add label={t('fashion.add_outfit')} shape={TALL} busy={busy} onClick={() => void run(store.addOutfits)} />
          </div>
          <p className="mt-3 flex items-start gap-2 text-[13px] text-text-secondary">
            <Info className="mt-0.5 size-3.5 shrink-0 text-text-muted" aria-hidden />
            <span>{t('fashion.outfit_hint')}</span>
          </p>
        </Card>
        <Card title={t('fashion.places')}>
          <div className="grid grid-cols-4 gap-3">
            {places.map((place) => (
              <div key={place.id} className="min-w-0">
                <Frame shape={WIDE}>
                  <Picture kind="place" id={place.id} alt={placeName(place)} />
                  {place.own && !looks.some((look) => look.place === place.id) && (
                    <Corner><IconButton icon={X} size="sm" label={t('fashion.remove_place')} disabled={busy} onClick={() => void run(() => store.removePlace(place.id))} /></Corner>
                  )}
                </Frame>
                <p className="mt-1.5 truncate text-[13px] font-medium" title={placeName(place)}>{placeName(place)}</p>
              </div>
            ))}
            <Add label={t('fashion.add_place')} shape={WIDE} busy={busy} onClick={() => void run(store.addPlaces)} />
          </div>
          <p className="mt-3 text-[13px] text-text-secondary">{t('fashion.place_hint')}</p>
        </Card>
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        <Card title={t('fashion.model')}>
          <Frame shape="aspect-square"><Picture kind="face" alt={t('fashion.model_name')} /></Frame>
          <p className="mt-2 text-[13px] font-medium">{t('fashion.model_name')}</p>
          <p className="mt-1 text-caption text-text-muted">{t('fashion.model_text')}</p>
        </Card>
        <Card title={t('fashion.pack_title')}>
          <p className="mb-2.5 text-[13px] text-text-secondary">{view.pack.ready ? t('fashion.pack_uses', { size: formatBytes(onDisk(view.pack)) }) : t('fashion.pack_gone')}</p>
          {view.pack.ready ? (
            <Button size="sm" icon={Trash2} disabled={busy} onClick={() => void removePack()}>{t('fashion.pack_remove')}</Button>
          ) : (
            <Button size="sm" icon={Download} onClick={() => store.browse(false)}>{t('fashion.pack_open')}</Button>
          )}
        </Card>
      </div>
    </div>
  );
}

const Corner = ({ children }: { children: React.ReactNode }) => <span className="absolute right-1.5 top-1.5 rounded-lg bg-surface-popover/90">{children}</span>;

function Outfit({ look, places }: { look: Look; places: Place[] }) {
  const store = useFashionStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const remove = async () => {
    // Without a picture there is nothing to lose: the person still has the photo.
    const yes = !look.picture || (await confirm({ title: t('fashion.remove_title'), text: t('fashion.remove_text'), confirmLabel: t('fashion.remove_yes'), danger: true }));
    if (yes) await run(() => store.removeOutfit(look.id));
  };
  const place = places.find(({ id }) => id === look.place);
  return (
    <div className="min-w-0">
      <Frame>
        {look.picture ? <><Picture kind="picture" id={look.id} version={look.picture} alt={t('fashion.worn', { name: look.name })} /><AIMark /></> : <Picture kind="outfit" id={look.id} alt={t('fashion.outfit_of', { name: look.name })} />}
        <Corner><IconButton icon={look.picture ? Trash2 : X} size="sm" label={t('fashion.remove_outfit')} disabled={busy || look.state === 'running'} onClick={() => void remove()} /></Corner>
      </Frame>
      <p className="mb-1.5 mt-1.5 truncate text-[13px] font-medium" title={look.name}>{look.name}</p>
      {look.picture ? (
        <Pill>{place ? placeName(place) : t('fashion.done')}</Pill>
      ) : (
        <Select label={t('fashion.place')} value={look.place} disabled={busy} options={places.map((one) => ({ value: one.id, label: placeName(one) }))} onChange={(to) => void run(() => store.setPlace(look.id, to))} />
      )}
    </div>
  );
}

function Add({ label, shape, busy, onClick }: { label: string; shape: string; busy: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      disabled={busy}
      onClick={onClick}
      className={cn('flex min-w-0 cursor-pointer flex-col items-center justify-center gap-2 self-start rounded-xl border-[1.5px] border-dashed border-text-muted/60 bg-surface-primary p-3 text-center text-[13px] font-medium text-text-secondary transition-colors hover:border-accent hover:text-text-primary disabled:opacity-60', shape, FOCUS)}
    >
      <ImagePlus className="size-5 text-accent" aria-hidden />
      {label}
    </button>
  );
}
