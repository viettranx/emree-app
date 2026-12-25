// Reading aloud for the fake Go side.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const VOICES = JSON.parse(readFileSync(join(import.meta.dirname, '../../internal/speak/voices.json'), 'utf8'));
const MB = 1e6;
export const voicePack = (more = {}) => ({ id: 'vieneu-tts-v3-turbo', name: 'VieNeu-TTS v3 Turbo', size: 640 * MB, terms: false, accepted: true, ready: true, shared: false, unpacking: false, broken: false, download: null, ...more });
const TEXTS = ['Kính chào quý khách.', 'Cửa hàng mở cửa từ 8 giờ sáng đến 21 giờ mỗi ngày.', 'Đơn từ 500.000 đồng được giao miễn phí trong nội thành.', 'Mời quý khách ghé xem bộ sưu tập mùa đông vừa về hôm nay.'];
/** changes: what differs for each sentence. */
export const reading = (changes = [], more = {}) => ({ id: 'r', title: 'Kính chào quý khách', voice: 'Hải Đăng', speed: 1, gap: 700, state: 'done', code: '', saved: false, lines: TEXTS.map((text, seq) => ({ seq, text, say: '', opens: seq === 0 || seq === 3, state: 'heard', doubt: false, take: 0, ms: 2000 + 60 * text.length, pause: seq ? 250 : 0, ...changes[seq] })), ...more });
export const fakeSpeak = (more = {}) => ({ pack: voicePack(), voices: VOICES, reading: null, listens: true, most: 90_000, ...more });

const silence = () => {
  const b = Buffer.alloc(44 + 96_000);
  b.write('RIFF'); b.writeUInt32LE(b.length - 8, 4); b.write('WAVEfmt ', 8); b.writeUInt32LE(16, 16); b.writeUInt16LE(1, 20); b.writeUInt16LE(1, 22);
  b.writeUInt32LE(48_000, 24); b.writeUInt32LE(96_000, 28); b.writeUInt16LE(2, 32); b.writeUInt16LE(16, 34); b.write('data', 36); b.writeUInt32LE(96_000, 40);
  return `data:audio/wav;base64,${b.toString('base64')}`;
};
export const speakCalls = (state) => ({
  'SpeakService.View': () => state.speak,
  'SpeakService.PickText': () => ({ name: 'gioi-thieu-san-pham', text: TEXTS.join(' '), cut: false }),
  'SpeakService.Sound': silence,
  'SpeakService.Sample': silence,
  'SpeakService.Save': () => 'Kính chào quý khách.m4a',
  ...Object.fromEntries(['Start', 'Stop', 'Go', 'Clear', 'Voice', 'Redo', 'Pace', 'Fetch', 'RemovePack'].map((name) => [`SpeakService.${name}`, () => true])),
});
