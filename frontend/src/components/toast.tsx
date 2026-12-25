import { CircleAlert, CircleCheck } from 'lucide-react';
import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { cn, TONE } from '../lib/class-names';

type Tone = 'ok' | 'err';
type Message = { text: string; tone: Tone };

/** Errors stay longer: they have to be read, not only noticed. */
const SHOWN_MS = { ok: 3200, err: 7000 };

const Context = createContext<((text: string, tone?: Tone) => void) | null>(null);

export function ToastProvider({ children }: { children: ReactNode }) {
  const [message, setMessage] = useState<Message | null>(null);
  const show = useCallback((text: string, tone: Tone = 'ok') => setMessage({ text, tone }), []);

  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => setMessage(null), SHOWN_MS[message.tone]);
    return () => clearTimeout(timer);
  }, [message]);

  const Icon = message?.tone === 'err' ? CircleAlert : CircleCheck;
  return (
    <Context value={show}>
      {children}
      {message &&
        createPortal(
          <div className="pointer-events-none fixed inset-x-0 top-[4.5rem] z-[80] flex justify-center">
            <div
              role={message.tone === 'err' ? 'alert' : 'status'}
              className={cn(
                'toast-in pointer-events-auto flex max-w-[80%] items-center gap-2.5 rounded-xl border bg-surface-popover px-4 py-2.5 shadow-[var(--shadow-3)]',
                message.tone === 'err' ? 'border-error/35' : 'border-success/30',
              )}
            >
              <Icon className={cn('size-4 shrink-0', TONE[message.tone])} aria-hidden />
              <span>{message.text}</span>
            </div>
          </div>,
          document.body,
        )}
    </Context>
  );
}

export function useToast() {
  const toast = useContext(Context);
  if (!toast) throw new Error('useToast needs a ToastProvider');
  return toast;
}
