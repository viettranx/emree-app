/*
 * Collects what the person says. Long speech is cut at a pause, because the models hear 30 seconds at once.
 * Sound without a voice is dropped: a model that hears silence makes words up.
 */

/** A frame is 20 ms. */
const PER_SECOND = 50;
const BEFORE = 0.6 * PER_SECOND; // kept in front of a voice, whose first sound is quiet
const AFTER = 0.5 * PER_SECOND; // kept behind a voice; longer quiet is left out
const ENOUGH = 18 * PER_SECOND; // a piece this long ends at the next pause
const PAUSE = 0.6 * PER_SECOND;
const LONGEST = 28 * PER_SECOND;
const SEARCH = 6 * PER_SECOND; // where a too long piece may be cut
const VOICE = 6; // frames that must be loud before it counts as a voice; a click on the table is shorter

const QUIETEST = 0.0015; // below this nothing is a voice, however quiet the room is
const LOUDER = 2.5; // how much louder than the room a voice is
const SPAN = 12; // a voice is at least this many times louder than the room at its loudest

export type Heard = {
  /** 0 is the quiet room, 1 the loudest this person has been lately. Microphones differ too much for a fixed scale. */
  strength: number;
  /** Somebody seems to speak right now. */
  voice: boolean;
};

export class SpeechCutter {
  private frames: Float32Array[] = [];
  private levels: number[] = [];
  private room = 0.003;
  private top = 0;
  private loud = 0;
  private quiet = 0;
  private spoken = false;

  constructor(private readonly onPiece: (piece: Float32Array[]) => void) {}

  push(frame: Float32Array): Heard {
    const level = Math.sqrt(frame.reduce((sum, sample) => sum + sample * sample, 0) / frame.length);
    // Follows a quieter room at once and a louder one slowly, so that a long sentence does not become "the room".
    this.room = level < this.room ? this.room * 0.8 + level * 0.2 : Math.min(this.room * 1.004 + 1e-6, 0.03);
    const floor = Math.max(QUIETEST / LOUDER, this.room);
    this.top = Math.max(level, this.top * 0.998, floor * SPAN);
    const strength = Math.max(0, Math.min(1, Math.log(level / (floor * 1.5) + 1e-9) / Math.log(this.top / (floor * 1.5))));
    const voice = level > Math.max(QUIETEST, this.room * LOUDER);
    // A long pause for thinking would only fill the piece.
    if (voice || !this.spoken || this.quiet < 2 * PER_SECOND) {
      this.frames.push(frame);
      this.levels.push(level);
    }
    this.loud = voice ? this.loud + 1 : Math.max(0, this.loud - 1);
    this.quiet = voice ? 0 : this.quiet + 1;
    if (this.loud >= VOICE) this.spoken = true;

    if (!this.spoken) this.drop(this.frames.length - BEFORE - this.loud * 2);
    else if (this.quiet >= PAUSE && this.frames.length >= ENOUGH) this.finish();
    else if (this.frames.length >= LONGEST) this.cutAtQuietest();
    return { strength, voice };
  }

  /** Hands over what is left. */
  finish() {
    if (this.spoken) this.hand(this.frames.length - Math.max(0, Math.min(this.quiet, 2 * PER_SECOND) - AFTER));
    this.drop(this.frames.length);
    this.spoken = false;
    this.loud = 0;
  }

  private cutAtQuietest() {
    let best = this.frames.length - SEARCH;
    for (let i = best; i < this.levels.length; i++) if ((this.levels[i] ?? 0) <= (this.levels[best] ?? 0)) best = i;
    this.hand(best);
    this.drop(best);
  }

  private hand(count: number) {
    this.onPiece(this.frames.slice(0, count));
  }

  private drop(count: number) {
    if (count <= 0) return;
    this.frames.splice(0, count);
    this.levels.splice(0, count);
  }
}

/** 16-bit samples as base64, which is what the Go side takes. */
export function toBase64(piece: Float32Array[]): string {
  const bytes = new DataView(new ArrayBuffer(piece.reduce((sum, frame) => sum + frame.length, 0) * 2));
  let at = 0;
  for (const frame of piece)
    for (const sample of frame) {
      bytes.setInt16(at, Math.max(-1, Math.min(1, sample)) * 32767, true);
      at += 2;
    }
  const all = new Uint8Array(bytes.buffer);
  let text = '';
  for (let i = 0; i < all.length; i += 8192) text += String.fromCharCode(...all.subarray(i, i + 8192));
  return btoa(text);
}
