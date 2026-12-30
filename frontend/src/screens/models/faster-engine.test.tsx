import { act, fireEvent, render, screen } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { expect, test, vi } from 'vitest';
import { DriverService } from '../../api/localai/internal/api';
import { State, Status } from '../../api/localai/internal/cuda';
import { FasterEngine } from './faster-engine';

vi.mock('../../api/localai/internal/api/driverservice');

test('the faster engine for NVIDIA cards is shown on its way, and can be tried again', async () => {
  let send: (event: { data: Status }) => void = () => {};
  vi.spyOn(Events, 'On').mockImplementation(((_: string, handle: typeof send) => { send = handle; return () => {}; }) as never);
  vi.mocked(DriverService.Engine).mockImplementation(() => Promise.resolve({ ok: true, data: new Status({ size: 600e6 }), error: null }) as never);
  const { container } = render(<FasterEngine />);
  await act(async () => {});
  expect(container.innerHTML).toBe('');
  const tell = (state: State, done = 0) => act(() => send({ data: new Status({ state, done, size: 600e6 }) }));
  tell(State.Fetching, 150e6);
  expect(screen.getByRole('progressbar').getAttribute('aria-valuenow')).toBe('25');
  tell(State.NoRoom);
  expect(screen.getByText(/dọn trống khoảng 2,4 GB/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Thử lại' }));
  expect(DriverService.FetchEngine).toHaveBeenCalledOnce();
  tell(State.Ready);
  expect(screen.getByText('Đã bật bản tăng tốc cho card NVIDIA')).toBeTruthy();
});
