import { Doubt } from '../../api/localai/internal/workflows/transcribe';
import { t, type TextKey } from '../../lib/translate';

const two = (n: number) => String(n).padStart(2, '0');

/** "24:02", or "1:24:02" for a place after the first hour. */
export function formatPlace(ms: number): string {
  const s = Math.floor(ms / 1000);
  const hours = Math.floor(s / 3600);
  return `${hours ? `${hours}:` : ''}${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
}

/** The names and terms a person typed, however they are parted. */
export const splitWords = (text: string) => text.split(/[,;\n]/).map((word) => word.trim()).filter(Boolean);

/** Why it stopped: reason() in internal/workflows/transcribe/desk.go. */
const REASONS: Record<string, TextKey> = { sound_gone: 'transcript.why_gone', disk_full: 'transcript.why_disk', engine: 'transcript.why_engine', language: 'transcript.why_language' };
export const tellWhy = (code: string) => t(REASONS[code] ?? 'transcript.why_other');

const DOUBTS: Partial<Record<Doubt, TextKey>> = {
  [Doubt.Unsure]: 'transcript.doubt_unsure',
  [Doubt.Cut]: 'transcript.doubt_cut',
  [Doubt.Repeated]: 'transcript.doubt_repeated',
  [Doubt.Phantom]: 'transcript.doubt_phantom',
};
export const tellDoubt = (doubt: Doubt) => t(DOUBTS[doubt] ?? 'transcript.doubt_unsure');
