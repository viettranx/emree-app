import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import * as Service from '../../api/localai/internal/api/workflowservice';
import type { PictureNeed } from '../../api/localai/internal/api';
import type { Manifest, Question } from '../../api/localai/internal/flow';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { OpenPictures } from '../../lib/open-models';
import { needsOf, PictureNeedNotes, useMissingNeeds } from './picture-needs';
import { QuestionCard } from './question-card';
import { WorkflowsProvider } from './workflows-context';

vi.mock('../../api/localai/internal/api/workflowservice');
const go = vi.mocked(Service);
const answer = <T,>(data: T) => Promise.resolve({ ok: true, data, error: null }) as never;
const show = async (page: React.ReactNode) => {
  render(<ToastProvider><ConfirmProvider><WorkflowsProvider>{page}</WorkflowsProvider></ConfirmProvider></ToastProvider>);
  await act(async () => { await new Promise((done) => setTimeout(done)); });
};
const need = (more: object, pack: object = {}) => ({ need: 'fashion', fits: true, pack: { id: 'h3', name: 'MiniMax H3', size: 75e9, ready: true, accepted: true, ...pack }, ...more }) as PictureNeed;

beforeEach(() => {
  vi.resetAllMocks();
  for (const call of [go.List, go.Questions, go.PictureNeeds]) call.mockImplementation(() => answer([]));
  go.Picture.mockImplementation(() => answer('data:image/jpeg;base64,AA'));
  go.Answer.mockImplementation(() => answer(true));
});

const picture = (id: string) => ({ kind: 'image', data: { id, name: `${id}.jpg`, size: 1 } });
const question = { run: 'r', node: 'check', item: 0, question: 'Ảnh nào?', editable: false, value: { list: true, items: [picture('a'), { gap: 'failed' }, picture('b')] } } as unknown as Question;

it('goes on with the pictures that stay chosen, by their places in the list', async () => {
  await show(<QuestionCard question={question} title="Duyệt" />);
  const [first, second] = screen.getAllByRole('checkbox');
  fireEvent.click(first as HTMLElement);
  fireEvent.click(second as HTMLElement);
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Dùng 0 ảnh đã chọn' }).disabled).toBe(true);
  fireEvent.click(second as HTMLElement);
  await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Dùng 1 ảnh đã chọn' })); });
  expect(go.Answer).toHaveBeenCalledWith('r', 'check', 0, { ok: true, keep: [2] });
});

it('says what a machine lacks for pictures, and leads to the page that fetches it', async () => {
  expect(needsOf(['image.dress@1', 'video.new@1', 'in.text@1'], { 'image.dress': { can: { pictures: 'fashion' } }, 'video.new': { can: { pictures: 'fashion' } } } as unknown as Record<string, Manifest>)).toEqual(['fashion']);
  const open = vi.fn();
  const Notes = () => <OpenPictures value={open}><PictureNeedNotes missing={useMissingNeeds(['fashion'])} /></OpenPictures>;
  go.PictureNeeds.mockImplementation(() => answer([need({}, { ready: false }), need({ need: 'image_gen' }, { ready: false })]));
  await show(<Notes />);
  fireEvent.click(screen.getByRole('button', { name: 'Tới trang tải' }));
  expect(open).toHaveBeenCalledWith('fashion');
});

it('offers nothing to fetch where it can never run', async () => {
  const Notes = () => <PictureNeedNotes missing={useMissingNeeds(['fashion'])} />;
  go.PictureNeeds.mockImplementation(() => answer([need({ fits: false }, { ready: false })]));
  await show(<Notes />);
  expect(screen.getByText(/NVIDIA từ 24 GB và RAM 32 GB/)).toBeTruthy();
  expect(screen.queryByRole('button')).toBeNull();
});
