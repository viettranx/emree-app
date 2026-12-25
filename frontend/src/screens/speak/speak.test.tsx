import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import * as Service from '../../api/localai/internal/api/speakservice';
import type { Line } from '../../api/localai/internal/speak';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { ModelsProvider } from '../models/models-context';
import { heardOf, Player } from './player';
import { SpeakProvider } from './speak-context';
import { SpeakScreen } from './speak-screen';

vi.mock('../../api/localai/internal/api/speakservice');
const go = vi.mocked(Service);
const answer = <T,>(data: T) => Promise.resolve({ ok: true, data, error: null }) as never;
const settle = () => act(async () => { await new Promise((done) => setTimeout(done)); });
const button = (name: string) => screen.getAllByRole<HTMLButtonElement>('button', { name })[0]!;

const pack = { id: 'v', name: 'Giọng', size: 6e8, terms: false, accepted: true, ready: true, shared: false, unpacking: false, broken: false, download: null };
const voices = [{ name: 'Hải Đăng', gender: 'male', region: 'north', style: 'natural' }, { name: 'Mai Anh', gender: 'female', region: 'north', style: 'news' }];
const line = (seq: number, more: Partial<Line> = {}): Line => ({ seq, text: `Câu ${seq}.`, say: '', opens: seq === 0, state: 'heard', doubt: false, take: 0, ms: 1000, pause: seq ? 250 : 0, ...more });
const reading = (lines: Line[], more = {}) => ({ id: 'r', title: 'Bài cũ', voice: 'Hải Đăng', speed: 1, gap: 700, state: 'done', code: '', saved: false, lines, ...more });
const open = async (more = {}) => {
  go.View.mockImplementation(() => answer({ pack, voices, reading: null, listens: true, most: 100, ...more }));
  render(<ToastProvider><ConfirmProvider><ModelsProvider><SpeakProvider><SpeakScreen onBack={() => {}} /></SpeakProvider></ModelsProvider></ConfirmProvider></ToastProvider>);
  await settle();
};

const play = vi.fn(() => Promise.resolve());
let sound: HTMLAudioElement;
beforeEach(() => {
  vi.resetAllMocks();
  play.mockImplementation(function (this: HTMLAudioElement) { sound = this; return Promise.resolve(); } as never);
  window.HTMLMediaElement.prototype.play = play;
  window.HTMLMediaElement.prototype.pause = () => {};
  for (const call of [go.Start, go.Redo, go.Voice]) call.mockImplementation(() => answer(true));
  go.Sound.mockImplementation(() => answer('data:audio/wav;base64,AA'));
});

it('asks before a reading that was not saved is replaced', async () => {
  await open({ reading: reading([line(0)]) });
  fireEvent.click(button('Tạo bài khác'));
  expect(button('Tạo giọng đọc').disabled).toBe(true);
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Chào bạn' } });
  fireEvent.click(button('Tạo giọng đọc'));
  await settle();
  expect(go.Start).not.toHaveBeenCalled();
  fireEvent.click(button('Tạo bài mới'));
  await settle();
  expect(go.Start).toHaveBeenCalledWith({ text: 'Chào bạn', title: '', voice: 'Hải Đăng', speed: 1, gap: 700 });
});

it('reads a sentence again the way it is written down', async () => {
  await open({ reading: reading([line(0), line(1, { doubt: true })]) });
  expect(screen.getByText('Có 1 câu nên nghe lại')).toBeTruthy();
  fireEvent.click(screen.getAllByRole('button', { name: 'Sửa cách đọc' })[1]!);
  fireEvent.change(screen.getByRole('textbox', { name: 'Đọc là' }), { target: { value: 'Câu một.' } });
  fireEvent.click(button('Đọc lại'));
  await settle();
  expect(go.Redo).toHaveBeenCalledWith(1, 'Câu một.');
});

it('plays what is there, one sentence after the other', async () => {
  const lines = [line(0), line(1), line(2, { state: 'waiting' }), line(3)];
  expect(heardOf(lines).map(({ seq }) => seq)).toEqual([0, 1]);
  const player = new Player(() => {});
  player.all(heardOf(lines), 1400);
  await settle();
  expect(go.Sound).toHaveBeenLastCalledWith(1);
  expect(sound.currentTime).toBeCloseTo(0.15);
  player.all(heardOf(lines), 0);
  await settle();
  sound.onended?.(new Event('ended'));
  expect(player.state.at).toBe(1000);
  await new Promise((done) => setTimeout(done, 300));
  expect(player.state).toMatchObject({ what: 'all', line: 1, at: 1250 });
  sound.onended?.(new Event('ended'));
  expect(player.state.what).toBe('');
});
