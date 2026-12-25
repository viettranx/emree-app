import { Plus, type LucideIcon } from 'lucide-react';
import { createContext, useCallback, useContext, useRef, useState, type FormEvent, type ReactElement, type ReactNode } from 'react';
import { t } from '../lib/translate';
import { Button } from './button';
import { Checkbox } from './checkbox';
import { Dialog } from './dialog';
import { ListRow } from './list-row';
import { TextField } from './text-field';

export type ConfirmRequest = {
  title: string;
  text?: string;
  confirmLabel: string;
  /** Instead of "Huỷ", which says nothing when the action itself is to cancel something. */
  cancelLabel?: string;
  danger?: boolean;
  /** A second way to say yes, as in "leave without saving". */
  extraLabel?: string;
  /** The thing the action touches. */
  thing?: { icon: LucideIcon | ReactElement; title: string; detail: ReactNode };
  /** What there is to know before saying yes, as a short list. */
  points?: { title: string; lines: string[] };
  /** One line to fill in. submit does the work while the dialog is open; the words it returns say what is wrong, and the dialog stays. */
  field?: { label: string; placeholder?: string; submit: (text: string, also: boolean) => Promise<string | null> };
  /** An extra "also do this" box. */
  also?: { label: string; /** A quiet line below. */ hint?: string; checked: boolean };
  /** A box that has to be ticked before the action can be confirmed. */
  mustTick?: string;
};
/** null when the person said no. */
export type ConfirmAnswer = { also: boolean; /** Yes, in the second way. */ extra?: true } | null;

const Context = createContext<((request: ConfirmRequest) => Promise<ConfirmAnswer>) | null>(null);

/** Holds the one confirm dialog of the app. */
export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [asked, setAsked] = useState<{ request: ConfirmRequest; answer: (answer: ConfirmAnswer) => void } | null>(null);
  const confirm = useCallback(
    (request: ConfirmRequest) =>
      new Promise<ConfirmAnswer>((resolve) => {
        const answer = (value: ConfirmAnswer) => {
          setAsked(null);
          resolve(value);
        };
        setAsked({ request, answer });
      }),
    [],
  );
  return (
    <Context value={confirm}>
      {children}
      {asked && <ConfirmDialog request={asked.request} onAnswer={asked.answer} />}
    </Context>
  );
}

export function useConfirm() {
  const confirm = useContext(Context);
  if (!confirm) throw new Error('useConfirm needs a ConfirmProvider');
  return confirm;
}

function ConfirmDialog({ request, onAnswer }: { request: ConfirmRequest; onAnswer: (answer: ConfirmAnswer) => void }) {
  const { title, text, confirmLabel, cancelLabel = t('common.cancel'), extraLabel, danger = false, thing, points, field, also, mustTick } = request;
  const [alsoChecked, setAlsoChecked] = useState(also?.checked ?? false);
  const [ticked, setTicked] = useState(false);
  const [written, setWritten] = useState('');
  const [wrong, setWrong] = useState('');
  const [busy, setBusy] = useState(false);
  const cancel = useRef<HTMLButtonElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const yes = async () => {
    if (field) {
      if (!written.trim() || busy) return;
      setBusy(true);
      const why = await field.submit(written.trim(), alsoChecked);
      setBusy(false);
      if (why) {
        setWrong(why);
        input.current?.focus();
        return;
      }
    }
    onAnswer({ also: alsoChecked });
  };
  return (
    <Dialog
      title={title}
      text={text}
      alert={danger}
      first={field ? input : cancel}
      onClose={() => onAnswer(null)}
      footer={
        <>
          {extraLabel && <Button variant="ghost" onClick={() => onAnswer({ also: alsoChecked, extra: true })}>{extraLabel}</Button>}
          <Button ref={cancel} onClick={() => onAnswer(null)}>{cancelLabel}</Button>
          <Button variant={danger ? 'danger' : 'primary'} loading={busy} disabled={(!!mustTick && !ticked) || (!!field && !written.trim())} onClick={() => void yes()}>{confirmLabel}</Button>
        </>
      }
    >
      {thing && <ListRow framed tone="accent" {...thing} />}
      {points && (
        <div className="rounded-xl border border-border bg-surface-primary p-3.5 text-[13px] text-text-primary">
          <p className="mb-1 font-semibold">{points.title}</p>
          <ul>{points.lines.map((line) => <li key={line} className="flex items-start gap-2 leading-[1.7]"><Plus className="mt-1 size-3.5 shrink-0 text-success" aria-hidden /><span className="min-w-0 [overflow-wrap:anywhere]">{line}</span></li>)}</ul>
        </div>
      )}
      {field && (
        <form onSubmit={(event: FormEvent) => { event.preventDefault(); void yes(); }}>
          <TextField
            field={input}
            label={field.label}
            placeholder={field.placeholder}
            value={written}
            error={wrong}
            onChange={(value) => {
              setWritten(value);
              setWrong('');
            }}
          />
        </form>
      )}
      {also && <Checkbox label={also.hint ? <>{also.label}<span className="block text-caption text-text-muted">{also.hint}</span></> : also.label} checked={alsoChecked} onChange={setAlsoChecked} />}
      {mustTick && <Checkbox label={mustTick} checked={ticked} onChange={setTicked} />}
    </Dialog>
  );
}
