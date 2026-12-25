import { TranslateService, type Languages } from '../../api/localai/internal/api';
import { TextResult } from '../../api/localai/internal/workflows/translate';
import { CallError, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import { t } from '../../lib/translate';
import type { TextDone, TextPiece } from '../../lib/translate-events';

/** The paragraphs that have arrived, by their number in the text. */
export type Parts = Record<number, string>;

export type TextState =
  | { status: 'idle' }
  /** id is null until Go has answered. After the last piece the whole translation is still being checked. */
  | { status: 'running'; id: string | null; parts: Parts }
  | { status: 'done'; result: TextResult }
  | { status: 'failed'; code: string; message: string; parts: Parts };

/** One pasted text at a time, as Go does. It lives above the pages, so it goes on while the person looks elsewhere. */
export class TextStore extends Store<{ text: TextState }> {
  /** Pieces can overtake the answer that says which text they belong to. */
  private early: TextPiece[] = [];
  private ended = new Set<string>();
  /** The paragraph in work and what it began with: a second beginning like the first means that its answer was refused. */
  private begun: { paragraph: number; text: string } | null = null;
  /** The next answer for a refused one. It is shown when it is complete, so that the paragraph is not emptied and written again before the person's eyes. */
  private redo: { paragraph: number; text: string } | null = null;

  constructor() {
    super({ text: { status: 'idle' } });
  }

  start = async (text: string, languages: Languages) => {
    if (this.state.text.status === 'running') return;
    this.early = [];
    this.ended.clear();
    this.begun = this.redo = null;
    this.set({ text: { status: 'running', id: null, parts: {} } });
    try {
      const id = await unwrap(TranslateService.StartText(text, languages), '');
      const parts = this.early.filter((piece) => piece.id === id).reduce(this.add, {});
      this.early = [];
      this.set({ text: { status: 'running', id, parts } });
      if (this.ended.has(id)) await this.finish(id);
    } catch (error) {
      this.fail(error);
    }
  };

  stop = () => {
    const { text } = this.state;
    // The end is told by the event that follows, also when the stop came too late.
    if (text.status === 'running' && text.id) void TranslateService.StopText(text.id);
  };

  onPiece = (piece: TextPiece) => {
    const { text } = this.state;
    if (text.status !== 'running') return;
    if (text.id === null) this.early.push(piece);
    else if (text.id === piece.id) {
      const parts = this.add(text.parts, piece);
      if (parts !== text.parts) this.set({ text: { ...text, parts } });
    }
  };

  onDone = ({ id }: TextDone) => {
    const { text } = this.state;
    if (text.status !== 'running') return;
    if (text.id === null) this.ended.add(id);
    else if (text.id === id) void this.finish(id);
  };

  private add = (before: Parts, { paragraph, text, reset }: TextPiece): Parts => {
    let parts = before;
    if (this.redo && this.redo.paragraph !== paragraph) {
      parts = { ...parts, [this.redo.paragraph]: this.redo.text };
      this.redo = null;
    }
    const shown = parts[paragraph] ?? '';
    if (reset) {
      const again = this.begun?.paragraph === paragraph && this.begun.text === text && shown !== text;
      this.begun = { paragraph, text };
      this.redo = again ? { paragraph, text } : null;
      return again ? parts : { ...parts, [paragraph]: text };
    }
    if (this.redo) {
      this.redo.text += text;
      return parts;
    }
    return { ...parts, [paragraph]: shown + text };
  };

  /** What was shown so far is not checked. Only the text that Go gives now is the translation. */
  private async finish(id: string) {
    try {
      const result = await unwrap(TranslateService.GetText(id), new TextResult());
      this.set({ text: { status: 'done', result } });
    } catch (error) {
      this.fail(error);
    }
  }

  private fail(error: unknown) {
    const { text } = this.state;
    const { code, message } = error instanceof CallError ? error : { code: 'unexpected', message: t('error.unexpected') };
    this.set({ text: { status: 'failed', code, message, parts: text.status === 'running' ? text.parts : {} } });
  }
}
