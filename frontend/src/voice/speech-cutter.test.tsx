import { expect, test } from 'vitest';
import { SpeechCutter, toBase64 } from './speech-cutter';

/** seconds of a tone; 0.001 is a quiet room, 0.1 a voice. */
const sound = (seconds: number, level: number) => Array.from({ length: seconds * 50 }, () => new Float32Array(320).fill(level));

function cut(...frames: Float32Array[][]) {
  const pieces: number[] = [];
  const cutter = new SpeechCutter((piece) => pieces.push(piece.length / 50));
  const heard = frames.flat().map((frame) => cutter.push(frame));
  return { pieces, heard, cutter };
}

test('silence and a knock never reach the model', () => {
  const { pieces, heard, cutter } = cut(sound(5, 0.001), sound(0.06, 0.4), sound(5, 0.001));
  cutter.finish();
  expect(pieces).toEqual([]);
  expect(heard.at(-1)?.voice).toBe(false);
});

test('short speech stays whole, and the quiet around it is left out', () => {
  const { pieces, cutter } = cut(sound(2, 0.001), sound(4, 0.1), sound(1, 0.001), sound(1, 0.1), sound(9, 0.001));
  expect(pieces).toEqual([]);
  cutter.finish();
  expect(pieces).toHaveLength(1);
  expect(pieces[0]).toBeGreaterThan(6.3);
  expect(pieces[0]).toBeLessThan(7.2);
});

test('long speech is cut at a pause', () => {
  const { pieces, cutter } = cut(sound(1, 0.001), sound(19, 0.1), sound(1, 0.001), sound(5, 0.1));
  expect(pieces).toHaveLength(1);
  expect(pieces[0]).toBeGreaterThan(19);
  expect(pieces[0]).toBeLessThan(20.2);
  cutter.finish();
  expect(pieces).toHaveLength(2);
});

test('somebody who never pauses is cut at the quietest place', () => {
  const { pieces } = cut(sound(1, 0.001), sound(24, 0.1), sound(0.1, 0.03), sound(6, 0.1));
  expect(pieces).toHaveLength(1);
  expect(pieces[0]).toBeGreaterThan(24);
  expect(pieces[0]).toBeLessThan(24.9);
});

test('samples are written as 16 bits', () => {
  expect(toBase64([new Float32Array([0, 1, -1, 2])])).toBe(btoa(String.fromCharCode(0, 0, 0xff, 0x7f, 1, 0x80, 0xff, 0x7f)));
});

test('a weak microphone is seen and heard as well as a strong one', () => {
  for (const [room, voice] of [[0.0005, 0.006], [0.002, 0.02], [0.004, 0.1]] as const) {
    const { heard, pieces, cutter } = cut(sound(1, room), sound(2, voice), sound(1, room));
    cutter.finish();
    expect(pieces).toHaveLength(1);
    expect(heard[50]!.voice).toBe(true); // the first 20 ms of the voice
    expect(heard[50]!.strength).toBeGreaterThan(0.5);
    expect(heard[45]!.strength).toBeLessThan(0.1);
  }
});
