import { Pencil, Plus, Trash2 } from 'lucide-react';
import { useRef, useState, type FormEvent } from 'react';
import { TranslateService } from '../../api/localai/internal/api';
import { Term } from '../../api/localai/internal/workflows/translate';
import { Button } from '../../components/button';
import { Checkbox } from '../../components/checkbox';
import { Dialog } from '../../components/dialog';
import { IconButton } from '../../components/icon-button';
import { Select } from '../../components/select';
import { TextField } from '../../components/text-field';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { LANGUAGES, languageName } from './languages';

type Props = { terms: Term[]; target: string; onChanged: () => Promise<void>; onClose: () => void };

/** Words that are always translated the way the person wants. */
export function TermsDialog({ terms, target, onChanged, onClose }: Props) {
  const none = () => new Term({ target_lang: target });
  const [draft, setDraft] = useState(none);
  const source = useRef<HTMLInputElement>(null);
  const { busy, run } = useAction();
  const { id, source: word, target: meaning, target_lang, do_not_translate: keep } = draft;
  const complete = word.trim() !== '' && (keep || meaning.trim() !== '');
  const edit = (change: Partial<Term>) => setDraft(new Term({ ...draft, ...change }));

  const save = (event: FormEvent) => {
    event.preventDefault();
    if (!complete || busy) return;
    void run(async () => {
      const saved = await unwrap(TranslateService.SaveTerm(draft), new Term());
      // Go tells words apart by their text, so a changed text made a new one.
      if (id && saved.id !== id) await unwrap(TranslateService.DeleteTerm(id), false);
      setDraft(none());
      await onChanged();
      source.current?.focus();
    });
  };
  const remove = (term: Term) =>
    void run(async () => {
      await unwrap(TranslateService.DeleteTerm(term.id), false);
      if (term.id === id) setDraft(none());
      await onChanged();
      source.current?.focus(); // the button that was pressed is gone
    }, t('terms.removed'));

  return (
    <Dialog wide title={t('terms.title')} text={t('terms.text')} first={source} onClose={onClose} footer={<Button onClick={onClose}>{t('common.close')}</Button>}>
      <form onSubmit={save} className="flex flex-col gap-2.5 rounded-xl border border-border bg-surface-primary p-3 text-text-primary dark:bg-surface-secondary">
        <div className="flex items-end gap-2">
          <TextField label={t('terms.source')} field={source} value={word} onChange={(value) => edit({ source: value })} />
          <TextField label={t('terms.target')} value={keep ? word : meaning} disabled={keep} onChange={(value) => edit({ target: value })} />
        </div>
        <div className="flex items-end gap-3">
          <Select label={t('terms.language')} options={LANGUAGES} value={target_lang} onChange={(value) => edit({ target_lang: value })} />
          <div className="flex-1"><Checkbox label={t('terms.keep')} checked={keep} onChange={(checked) => edit({ do_not_translate: checked })} /></div>
          <Button type="submit" variant="primary" icon={id ? undefined : Plus} disabled={!complete} loading={busy}>{t(id ? 'terms.save' : 'terms.add')}</Button>
        </div>
      </form>
      {terms.length > 0 && (
        <table className="w-full table-fixed text-left text-text-primary">
          <thead className="text-caption text-text-secondary">
            <tr>
              <th className="py-1.5 pr-3 font-medium">{t('terms.source')}</th>
              <th className="py-1.5 pr-3 font-medium">{t('terms.target')}</th>
              <th className="w-28 py-1.5 pr-3 font-medium">{t('terms.language')}</th>
              <th className="w-[72px]"><span className="sr-only">{t('terms.actions')}</span></th>
            </tr>
          </thead>
          <tbody>
            {terms.map((term) => (
              <tr key={term.id} className="border-t border-border [overflow-wrap:anywhere]">
                <td className="py-1.5 pr-3">{term.source}</td>
                <td className={term.do_not_translate ? 'py-1.5 pr-3 text-text-muted' : 'py-1.5 pr-3'}>{term.do_not_translate ? t('terms.kept') : term.target}</td>
                <td className="py-1.5 pr-3 text-caption text-text-secondary">{languageName(term.target_lang)}</td>
                <td className="py-1.5">
                  <span className="flex">
                    <IconButton size="sm" icon={Pencil} label={t('terms.edit', { word: term.source })} onClick={() => { setDraft(term); source.current?.focus(); }} />
                    <IconButton size="sm" icon={Trash2} label={t('terms.remove', { word: term.source })} disabled={busy} onClick={() => remove(term)} />
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Dialog>
  );
}
