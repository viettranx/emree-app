import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import * as Reports from '../../api/localai/internal/api/reportsservice';
import * as Service from '../../api/localai/internal/api/workflowservice';
import type { WorkflowView } from '../../api/localai/internal/api';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { FormPage } from './form-page';
import { WorkflowsProvider } from './workflows-context';

vi.mock('../../api/localai/internal/api/workflowservice');
vi.mock('../../api/localai/internal/api/reportsservice');
vi.mock('../models/picture-reader', () => ({ usePictureReader: () => null, PictureReader: () => null }));
vi.mock('../../lib/settings-context', () => ({ useSettings: () => ({ state: { status: 'loading' } }) }));
const go = vi.mocked(Service);
const reports = vi.mocked(Reports);
const answer = <T,>(data: T) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = (code: string) => Promise.resolve({ ok: false, data: null, error: { code, message_vi: code } }) as never;

const columns = ['Khách cần trả', 'Tổng tiền hàng', 'Cột X'].map((name) => ({ name, samples: ['1'] }));
const table = (more: object) => ({ id: 'sales', name: 'Bảng', filled: true, columns, roles: [{ id: 'amount', name: 'Doanh thu', needed: true, column: 'Khách cần trả', sample: '1' }], ask: [], missing: [], unknown: [], from: '', to: '', said: {}, ...more });
const opened = (more: object, session = 's') => ({ session, tables: [table(more)] });
const ASK = { ask: [{ role: 'amount', name: 'Doanh thu', choices: ['Khách cần trả', 'Tổng tiền hàng'].map((column, i) => ({ column, hint: '', best: i === 0, samples: [] })) }] };
const view = {
  graph: { id: 'w', nodes: [{ id: 'file', type: 'in.file@1' }], edges: [] },
  form: [{ node: 'file', type: 'in.file', settings: { name: 'Tệp bán hàng', required: true }, endings: ['.xlsx'], many: false, max_size: 9, report: 'sum', table: 0 }],
} as unknown as WorkflowView;
const run = () => screen.getByRole<HTMLButtonElement>('button', { name: 'Chạy' });
const press = (button: HTMLElement) => act(async () => { fireEvent.click(button); });
const choose = async () => {
  render(<ToastProvider><ConfirmProvider><WorkflowsProvider><FormPage view={view} manifests={{}} onRun={() => {}}>{null}</FormPage></WorkflowsProvider></ConfirmProvider></ToastProvider>);
  await press(screen.getByRole('button', { name: 'Chọn tệp' }));
};

beforeEach(() => {
  vi.resetAllMocks();
  for (const call of [go.List, go.Questions, go.PictureNeeds, go.Runs]) call.mockImplementation(() => answer([]));
  go.PickFiles.mockImplementation(() => answer([{ id: 'a', name: 'Bán hàng.xlsx', size: 1 }]));
  go.Start.mockImplementation(() => answer({ run: '', problems: [] }));
  reports.Close.mockImplementation(() => answer(true));
  reports.Guess.mockImplementation(() => answer([]));
});
const started = () => go.Start.mock.calls[0]?.[1].form;

it('gives the run what was chosen where the app asked', async () => {
  go.Columns.mockImplementation(() => answer(opened(ASK)));
  reports.Assign.mockImplementation((_session, _table, said) => answer(opened({ said })));
  await choose();
  expect(go.Columns).toHaveBeenCalledWith('w', 'sum', { file: { id: 'a', name: 'Bán hàng.xlsx', size: 1 } });
  await press(screen.getByRole('radio', { name: /Tổng tiền hàng/ }));
  await press(run());
  expect(reports.Assign).toHaveBeenCalledWith('s', 'sales', { amount: 'Tổng tiền hàng' }, true);
  expect(started()).toMatchObject({ sum: { sales: { amount: 'Tổng tiền hàng' } } });
});

it('waits for a column that a report needs, also when Go has closed the file meanwhile', async () => {
  go.Columns.mockImplementationOnce(() => answer(opened({ missing: [{ id: 'amount', name: 'Doanh thu' }] }))).mockImplementation(() => answer(opened({ missing: [{ id: 'amount', name: 'Doanh thu' }] }, 'new')));
  reports.Assign.mockImplementation((session, _table, said) => (session === 'new' ? answer(opened({ said }, 'new')) : refusal('report_closed')));
  await choose();
  expect(run().disabled).toBe(true);
  screen.getByText('Chọn cột doanh thu rồi mới chạy được');
  await press(screen.getByRole('button', { name: 'Doanh thu: Chọn cột' }));
  await press(screen.getByRole('menuitemradio', { name: /Cột X/ }));
  expect(run().disabled).toBe(false);
  await press(run());
  expect(started()).toMatchObject({ sum: { sales: { amount: 'Cột X' } } });
});

it('sends nothing about columns that nobody changed', async () => {
  go.Columns.mockImplementation(() => answer(opened({})));
  await choose();
  screen.getByText('Đã nhận ra đủ cột');
  await press(run());
  expect(started()).not.toHaveProperty('sum');
});

it('uses what the model guessed only after the person agreed, and as they changed it', async () => {
  const lacks = { missing: [{ id: 'amount', name: 'Doanh thu' }], unknown: ['Cột X'], roles: [{ id: 'amount', name: 'Doanh thu', needed: true, column: '', sample: '' }] };
  go.Columns.mockImplementation(() => answer(opened(lacks)));
  reports.Guess.mockImplementation(() => answer([{ role: 'amount', name: 'Doanh thu', column: 'Cột X', samples: ['1'] }]));
  reports.Assign.mockImplementation((_session, _table, said) => answer(opened({ said })));
  await choose();
  expect(reports.Guess).toHaveBeenCalledWith('s', 'sales');
  expect(reports.Assign).not.toHaveBeenCalled();
  expect(run().disabled).toBe(true);
  await press(screen.getByRole('button', { name: 'Doanh thu: Cột X' }));
  await press(screen.getByRole('menuitemradio', { name: /Tổng tiền hàng/ }));
  await press(screen.getByRole('button', { name: 'Đúng rồi, dùng các cột này' }));
  expect(reports.Assign).toHaveBeenCalledWith('s', 'sales', { amount: 'Tổng tiền hàng' }, true);
  expect(run().disabled).toBe(false);
});

it('lets the person choose as ever when there is no model', async () => {
  go.Columns.mockImplementation(() => answer(opened({ missing: [{ id: 'amount', name: 'Doanh thu' }] })));
  reports.Guess.mockImplementation(() => refusal('no_model'));
  await choose();
  screen.getByRole('button', { name: 'Doanh thu: Chọn cột' });
  expect(screen.queryByText('no_model')).toBeNull();
});
