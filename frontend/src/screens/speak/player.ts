import { useEffect, useState, useSyncExternalStore } from 'react';
import { SpeakService } from '../../api/localai/internal/api';
import type { Line } from '../../api/localai/internal/speak';
import { messageOf, unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { Store } from '../../lib/store';
import { isThere } from './speak-store';

export type Playing = {
  /** "all", "line 3" or "voice Mai Anh"; empty when it is silent. */
  what: string;
  /** Where the whole reading is, in milliseconds. */
  at: number;
  /** The sentence that can be heard, or -1. */
  line: number;
};

/** What of the reading can be heard so far, up to the first sentence that is still to come. */
export function heardOf(lines: Line[]): Line[] {
  const waiting = lines.findIndex(({ state }) => state === 'waiting');
  return (waiting < 0 ? lines : lines.slice(0, waiting)).filter(isThere);
}
export const lengthOf = (lines: Line[]) => lines.reduce((sum, { ms, pause }, i) => sum + ms + (i ? pause : 0), 0);

/** Plays one sentence after the other, so that a long text needs no long file. */
export class Player extends Store<Playing> {
  private sound = new Audio();
  private turn = 0; // whatever began before the last start or stop does not count any more
  private timer = 0;

  constructor(private onWrong: (message: string) => void) {
    super({ what: '', at: 0, line: -1 });
  }

  stop = () => {
    this.turn++;
    window.clearTimeout(this.timer);
    this.sound.pause();
    this.sound.onended = this.sound.ontimeupdate = this.sound.onerror = null;
    this.set({ what: '', line: -1 });
  };
  /** Another reading or another speed begins at the beginning. */
  rewind = () => {
    this.stop();
    this.set({ at: 0 });
  };

  voice = (name: string) => this.begin(`voice ${name}`, (turn) => this.say(turn, SpeakService.Sample(name), 0, () => {}, this.stop));
  line = (line: Line) =>
    this.begin(`line ${line.seq}`, (turn) => {
      this.set({ line: line.seq });
      return this.say(turn, SpeakService.Sound(line.seq), 0, () => {}, this.stop);
    });
  /** Plays everything from a place on, in milliseconds. */
  all = (lines: Line[], from: number) =>
    this.begin('all', (turn) => {
      let start = 0;
      let i = 0;
      const into = from >= lengthOf(lines) - 200 ? 0 : from;
      for (; i < lines.length - 1; i++) {
        const next = start + (lines[i]?.ms ?? 0) + (lines[i + 1]?.pause ?? 0);
        if (next > into) break;
        start = next;
      }
      return this.from(turn, lines, i, start, into - start);
    });

  private from = async (turn: number, lines: Line[], i: number, start: number, skip: number): Promise<void> => {
    const line = lines[i];
    if (!line) return this.stop();
    this.set({ line: line.seq, at: start + skip });
    const end = start + line.ms;
    await this.say(turn, SpeakService.Sound(line.seq), skip, (ms) => this.set({ at: Math.min(start + ms, end) }), () => {
      const next = lines[i + 1];
      this.set({ at: end });
      if (!next) return this.stop();
      this.timer = window.setTimeout(() => void this.from(turn, lines, i + 1, end + next.pause, 0), next.pause);
    });
  };

  private begin(what: string, play: (turn: number) => Promise<void>) {
    this.stop();
    this.set({ what });
    void play(this.turn);
  }

  private async say(turn: number, answer: ReturnType<typeof SpeakService.Sound>, skip: number, onTime: (ms: number) => void, onEnd: () => void) {
    try {
      const url = await unwrap(answer, '');
      if (turn !== this.turn) return;
      const { sound } = this;
      sound.src = url;
      if (skip > 0) sound.currentTime = skip / 1000;
      sound.ontimeupdate = () => turn === this.turn && onTime(sound.currentTime * 1000);
      sound.onended = () => turn === this.turn && onEnd();
      await sound.play();
    } catch (error) {
      if (turn !== this.turn) return;
      this.stop();
      this.onWrong(error instanceof DOMException ? t('speak.no_sound') : messageOf(error));
    }
  }
}

/** The one player of a page. It is silent once the page is left. */
export function usePlayer(onWrong: (message: string) => void): [Player, Playing] {
  const [player] = useState(() => new Player(onWrong));
  useEffect(() => player.stop, [player]);
  return [player, useSyncExternalStore(player.subscribe, () => player.state)];
}
