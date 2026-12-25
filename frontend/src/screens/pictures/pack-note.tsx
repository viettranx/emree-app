import { Download, Lock } from 'lucide-react';
import { useRef, useState, type ReactNode } from 'react';
import type { FashionPack, PictureWork } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { Checkbox } from '../../components/checkbox';
import { useConfirm } from '../../components/confirm-dialog';
import { Dialog } from '../../components/dialog';
import { Note } from '../../components/note';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { onDisk } from '../fashion/fashion-store';
import { PackState, usePackBusy } from '../fashion/pack-state';
import { TermsText } from '../fashion/terms';
import { usePicturesStore } from './pictures-context';
import type { Work } from './pictures-store';

export const isUsable = ({ pack, fits }: PictureWork) => fits && pack.ready && pack.accepted;

/** Why the pictures cannot be made yet and what to do about it, right where the person wants to make them. Nothing when all is well. */
export function PackNote({ work, state, locked }: { work: Work; state: PictureWork; /** What this machine lacks. */ locked: ReactNode }) {
  const store = usePicturesStore();
  const { busy, run } = useAction();
  const [asking, setAsking] = useState(false);
  const { pack, fits } = state;
  const moving = usePackBusy(pack);
  if (!fits) return <Note tone="muted" icon={Lock} title={t(`picture.${work}_locked`)}>{locked}</Note>;
  if (isUsable(state)) return null;
  const fetch = () => void run(() => store.fetch(work, true));
  if (moving) return <PackState pack={pack} title={pack.name} named busy={busy} onAgain={fetch} />;
  const terms = pack.terms && !pack.accepted;
  const size = formatBytes(pack.size);
  return (
    <>
      <Note tone="info" icon={Download} title={pack.ready ? t('picture.pack_accept', { name: pack.name }) : t('picture.pack_needed', { name: pack.name, size })} action={<Button size="sm" variant="primary" disabled={busy} onClick={() => (terms ? setAsking(true) : fetch())}>{pack.ready ? t('picture.pack_read') : t('picture.pack_get')}</Button>}>
        {!pack.ready && t(`picture.${work}_pack_text`)}
      </Note>
      {asking && <TermsDialog pack={pack} onClose={() => setAsking(false)} onYes={fetch} />}
    </>
  );
}

function TermsDialog({ pack, onClose, onYes }: { pack: FashionPack; onClose: () => void; onYes: () => void }) {
  const first = useRef<HTMLButtonElement>(null);
  const [agreed, setAgreed] = useState(false);
  return (
    <Dialog
      title={t('fashion.terms_title')}
      first={first}
      onClose={onClose}
      footer={
        <>
          <Button ref={first} onClick={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" disabled={!agreed} onClick={() => { onClose(); onYes(); }}>{pack.ready ? t('fashion.pack_accept') : t('fashion.pack_get', { size: formatBytes(pack.size) })}</Button>
        </>
      }
    >
      <div className="text-text-primary">
        <TermsText />
        <Checkbox label={t('fashion.terms_agree')} checked={agreed} onChange={setAgreed} />
      </div>
    </Dialog>
  );
}

/** How much room the model takes, and the way to get it back. Models that came for outfits are removed there. */
export function PackRoom({ work, pack }: { work: Work; pack: FashionPack }) {
  const store = usePicturesStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  if (!pack.ready || pack.shared) return null;
  const size = formatBytes(onDisk(pack));
  const remove = async () => {
    const yes = await confirm({ title: t('picture.pack_remove_title', { name: pack.name }), text: t('picture.pack_remove_text', { size }), confirmLabel: t('picture.pack_remove'), danger: true });
    if (yes) await run(() => store.removePack(work));
  };
  return (
    <p className="flex flex-wrap items-center gap-x-1 text-caption text-text-muted">
      {t('picture.pack_uses', { name: pack.name, size })}
      <Button size="sm" variant="ghost" className="-ml-2.5" disabled={busy} onClick={() => void remove()}>{t('picture.pack_remove')}</Button>
    </p>
  );
}
