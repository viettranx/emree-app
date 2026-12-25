import { KeyRound, TriangleAlert } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { WebService } from '../../api/localai/internal/api';
import type { Source } from '../../api/localai/internal/web';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { Fold } from '../../components/fold';
import { ListRow } from '../../components/list-row';
import { Note } from '../../components/note';
import { Select } from '../../components/select';
import { TextField } from '../../components/text-field';
import { useToast } from '../../components/toast';
import { messageOf, unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';

const NAMES: Record<string, string> = { tavily: 'Tavily', exa: 'Exa', brave: 'Brave Search', duckduckgo: 'DuckDuckGo' };
const nameOf = (id: string) => NAMES[id] ?? id;
const CHOICES = ['auto', 'duckduckgo', 'exa', 'tavily', 'brave'] as const;
const PAGE_SIZES = ['auto', 'short', 'long'] as const;

type Props = { sources: Source[]; values: Record<string, unknown>; onSave: (key: string, value: string) => void };

/** Which search services are asked, with whose key, and how much of a page is read. */
export function WebAdvanced({ sources, values, onSave }: Props) {
  const source = CHOICES.find((one) => one === values['web.source']) ?? 'auto';
  const size = PAGE_SIZES.find((one) => one === values['web.page_size']) ?? 'auto';
  const [first = '', ...others] = sources.filter(({ needs_key, has_key }) => !needs_key || has_key).map(({ id }) => nameOf(id));
  const missing = sources.some(({ id, needs_key, has_key }) => id === source && needs_key && !has_key);
  return (
    <Fold title={t('models.advanced')}>
      <div>
        <Select label={t('sites.source')} options={CHOICES.map((value) => ({ value, label: value === 'auto' ? t('sites.source_auto') : nameOf(value) }))} value={source} onChange={(value) => onSave('web.source', value)} />
        <p className="mt-1.5 text-caption text-text-secondary">
          {source === 'auto' ? t('sites.source_about_auto', { first, others: others.join(t('sites.source_then')) }) : t(source === 'duckduckgo' ? 'sites.source_about_duckduckgo' : 'sites.source_about_one', { name: nameOf(source) })}
        </p>
      </div>
      {missing && <Note tone="warn" icon={TriangleAlert}>{t('sites.key_missing', { name: nameOf(source) })}</Note>}
      <section>
        <h3 className="text-[13px] font-semibold">{t('sites.keys')}</h3>
        <p className="mb-2.5 text-caption text-text-secondary">{t('sites.keys_text')}</p>
        <div className="flex flex-col gap-3">
          {sources.filter(({ takes_key }) => takes_key).map((one) => (one.has_key ? <HeldKey key={one.id} id={one.id} /> : <NewKey key={one.id} id={one.id} />))}
        </div>
      </section>
      <div>
        <Select label={t('sites.page_size')} options={PAGE_SIZES.map((value) => ({ value, label: t(`sites.page_size_${value}`) }))} value={size} onChange={(value) => onSave('web.page_size', value)} />
        <p className="mt-1.5 text-caption text-text-secondary">{t('sites.page_size_text')}</p>
      </div>
    </Fold>
  );
}

/** The key itself never comes back from the keychain, so there is nothing to show but that it is there. */
function HeldKey({ id }: { id: string }) {
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const name = nameOf(id);
  const remove = async () => {
    const yes = await confirm({ title: t('sites.key_remove_title', { name }), text: t('sites.key_remove_text', { name }), confirmLabel: t('sites.key_remove'), danger: true });
    if (yes) await run(async () => void (await unwrap(WebService.RemoveKey(id), false)), t('sites.key_removed', { name }));
  };
  return (
    <ListRow framed icon={KeyRound} tone="ok" title={name} detail={t('sites.key_held')}>
      <Button size="sm" loading={busy} aria-label={t('sites.key_remove_of', { name })} onClick={() => void remove()}>{t('sites.key_remove')}</Button>
    </ListRow>
  );
}

function NewKey({ id }: { id: string }) {
  const toast = useToast();
  const [key, setKey] = useState('');
  const [wrong, setWrong] = useState('');
  const [busy, setBusy] = useState(false);
  const name = nameOf(id);
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!key.trim() || busy) return;
    setBusy(true);
    try {
      await unwrap(WebService.SetKey(id, key.trim()), false);
      setKey('');
      toast(t('sites.key_saved', { name }));
    } catch (error) {
      setWrong(messageOf(error));
    }
    setBusy(false);
  };
  return (
    <form onSubmit={(event) => void save(event)} className="flex items-start gap-2">
      <TextField
        secret
        label={t('sites.key_of', { name })}
        placeholder={t('sites.key_paste')}
        value={key}
        error={wrong}
        onChange={(value) => {
          setKey(value);
          setWrong('');
        }}
      />
      {/* Beside the field, not beside its name. */}
      <Button type="submit" className="mt-[28px]" loading={busy} disabled={!key.trim()} aria-label={t('sites.key_save_of', { name })}>{t('sites.key_save')}</Button>
    </form>
  );
}
