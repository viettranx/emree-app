import { act, fireEvent, render, screen } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { t } from '../lib/translate';
import { useDictation } from './use-dictation';
import { VoiceRow } from './voice-row';

let loaded = () => {};
vi.mock('../api/localai/internal/api', () => ({
  VoiceService: { Prepare: () => new Promise((resolve) => (loaded = () => resolve({ ok: true, data: true, error: null }))) },
}));
vi.mock('./microphone', async (original) => ({ ...(await original<object>()), openMicrophone: async () => ({ close: () => {} }) }));

function Row() {
  const voice = useDictation({ onWords: () => {}, onProblem: () => {} });
  return voice.state === 'off' ? <button onClick={voice.start}>start</button> : <VoiceRow voice={voice} />;
}

test('the microphone turns while the model that hears loads', async () => {
  vi.useFakeTimers();
  render(<Row />);
  await act(async () => void fireEvent.click(screen.getByText('start')));
  expect(screen.queryByRole('img')).toBeNull(); // a loaded model answers at once: nothing may flash
  await act(() => vi.advanceTimersByTimeAsync(300));
  expect(screen.getByRole('img', { name: t('voice.loading') }).dataset.tip).toBe(t('voice.loading_tip'));
  await act(async () => loaded());
  expect(screen.queryByRole('img')).toBeNull();
  vi.useRealTimers();
});
