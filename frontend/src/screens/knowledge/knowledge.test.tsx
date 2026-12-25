import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import * as Service from '../../api/localai/internal/api/knowledgeservice';
import { Added } from '../../api/localai/internal/api';
import { Hit, Reply, Set as KnowledgeSet, Source } from '../../api/localai/internal/knowledge';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { CitedText } from './cited-text';
import { markWords, shortened } from './found-words';
import { KnowledgeProvider } from './knowledge-context';
import { KnowledgeScreen } from './knowledge-screen';
import { KnowledgeStore } from './knowledge-store';
import { KNOWLEDGE_LIST, type KnowledgeView } from './knowledge-view';
import { tellAdded } from './use-add-documents';

vi.mock('../../api/localai/internal/api/knowledgeservice');
vi.mock('../chat/running-pills', () => ({ WaitingPill: ({ label }: { label: string }) => <p>{label}</p> }));

const good = (data: unknown) => ({ ok: true, data, error: null });
const answer = (data: unknown) => Promise.resolve(good(data)) as never;
const hits = ['quy-trinh.docx', 'noi-quy.pdf'].map((name, i) => new Hit({ piece: i + 1, source: `s${i}`, name, place: `trang ${i + 1}`, text: `Đoạn ${i + 1}` }));
const reply = (text: string) => new Reply({ found: true, text, sources: hits });

/** A question whose answer comes when the test says so. */
function later() {
  let tell = (_: Reply) => {};
  const cancel = vi.fn();
  const call = Object.assign(new Promise((resolve) => (tell = (data) => resolve(good(data)))), { cancel });
  vi.mocked(Service.Ask).mockReturnValueOnce(call as never);
  return { tell: (data: Reply) => tell(data), cancel };
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(Service.List).mockImplementation(() => answer([new KnowledgeSet({ id: 'kho', name: 'Vận hành kho', sources: 1 }), new KnowledgeSet({ id: 'khach', name: 'Khách hàng', sources: 1 })]));
  vi.mocked(Service.Sources).mockImplementation(() => answer([new Source({ id: 's0', name: 'quy-trinh.docx', size: 10 })]));
});

describe('an answer', () => {
  it('has a button for each source and leaves everything else as text', () => {
    const show = vi.fn();
    const { container } = render(<CitedText text={'Gọi khách trước. [1]\n- <img src=x onerror=alert(1)> **đậm** [2] [9]'} sources={hits} onShow={show} />);
    expect(screen.getAllByRole('button').map((one) => one.getAttribute('aria-label'))).toEqual(['Nguồn 1: quy-trinh.docx, trang 1', 'Nguồn 2: noi-quy.pdf, trang 2']);
    expect(container.querySelector('img')).toBeNull();
    expect(container.textContent).toContain('<img src=x onerror=alert(1)> đậm');
    expect(container.textContent).toContain('[9]'); // names nothing, so it is no button
    fireEvent.click(screen.getByRole('button', { name: /^Nguồn 2/ }));
    expect(show).toHaveBeenCalledWith(hits[1]);
  });
});

it('opens a new set and says that it was made', async () => {
  const made = new KnowledgeSet({ id: 'moi', name: 'Hợp đồng' });
  vi.mocked(Service.List).mockImplementationOnce(() => answer([])).mockImplementation(() => answer([made]));
  vi.mocked(Service.Create).mockImplementation(() => answer(made));
  vi.mocked(Service.Sources).mockImplementation(() => answer([]));
  render(<ToastProvider><ConfirmProvider><KnowledgeProvider><Pages /></KnowledgeProvider></ConfirmProvider></ToastProvider>);
  fireEvent.click(await screen.findByRole('button', { name: 'Tạo bộ đầu tiên' }));
  fireEvent.change(screen.getByRole('textbox', { name: 'Tên bộ' }), { target: { value: ' Hợp đồng ' } });
  fireEvent.click(screen.getByRole('button', { name: 'Tạo bộ' }));
  expect((await screen.findByRole('status')).textContent).toBe('Đã tạo bộ “Hợp đồng”');
  expect(screen.getByRole('heading', { name: 'Hợp đồng' })).toBeTruthy();
  expect(screen.queryByRole('dialog')).toBeNull();
});

describe('the page of a set', () => {
  const show = async () => {
    render(<ToastProvider><ConfirmProvider><KnowledgeProvider><Pages /></KnowledgeProvider></ConfirmProvider></ToastProvider>);
    fireEvent.click(await screen.findByRole('button', { name: /^Vận hành kho/ }));
    return screen.findByRole<HTMLTextAreaElement>('textbox', { name: 'Câu hỏi cho bộ này' });
  };
  const type = (field: HTMLElement, value: string) => fireEvent.change(field, { target: { value } });

  it('asks with Enter, but not while a letter is being composed', async () => {
    const field = await show();
    const { tell } = later();
    type(field, 'Giao hàng thế nào?');
    fireEvent.keyDown(field, { key: 'Enter', isComposing: true });
    fireEvent.keyDown(field, { key: 'Enter', keyCode: 229 });
    fireEvent.keyDown(field, { key: 'Enter', shiftKey: true });
    expect(Service.Ask).not.toHaveBeenCalled();
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(Service.Ask).toHaveBeenCalledWith('kho', 'Giao hàng thế nào?');
    expect(field.value).toBe('');

    // The next one can be written meanwhile, and is not sent.
    type(field, 'Còn ca tối?');
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(Service.Ask).toHaveBeenCalledTimes(1);
    expect(field.value).toBe('Còn ca tối?');
    await act(async () => tell(reply('Gọi trước. [1]')));
    expect(screen.getByText(/Gọi trước/)).toBeTruthy();
  });

  it('says that nothing was found, and offers to add documents', async () => {
    const field = await show();
    vi.mocked(Service.Ask).mockImplementation(() => answer(new Reply({ dropped: 2 })));
    type(field, 'Giá thuê năm sau?');
    fireEvent.click(screen.getByRole('button', { name: 'Hỏi' }));
    const answers = within(await screen.findByRole('region', { name: 'Các câu đã hỏi' }));
    expect(await answers.findByText('Không thấy trong bộ này')).toBeTruthy();
    expect(answers.getByText(/App không đoán/)).toBeTruthy();
    expect(answers.getByText(/đã bỏ 2 câu/)).toBeTruthy();
    expect(answers.getByRole('button', { name: 'Thêm tài liệu' })).toBeTruthy();
  });

  it('shows the places when no sentence could be kept', async () => {
    const field = await show();
    vi.mocked(Service.Ask).mockImplementation(() => answer(new Reply({ dropped: 1, sources: hits })));
    type(field, 'Giá thuê năm sau?');
    fireEvent.click(screen.getByRole('button', { name: 'Hỏi' }));
    const answers = within(await screen.findByRole('region', { name: 'Các câu đã hỏi' }));
    expect(await answers.findByText(/chưa đủ chắc để trả lời/)).toBeTruthy();
    expect(answers.getByText('Lấy từ')).toBeTruthy();
  });

  it('keeps an answer that comes after leaving with its own set', async () => {
    const field = await show();
    const { tell } = later();
    type(field, 'Giao hàng thế nào?');
    fireEvent.keyDown(field, { key: 'Enter' });
    fireEvent.click(screen.getByRole('button', { name: 'Quay lại' }));
    fireEvent.click(await screen.findByRole('button', { name: /^Khách hàng/ }));
    await screen.findByRole('textbox', { name: 'Câu hỏi cho bộ này' });
    await act(async () => tell(reply('Gọi trước. [1]')));
    expect(screen.queryByText(/Gọi trước/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Quay lại' }));
    fireEvent.click(await screen.findByRole('button', { name: /^Vận hành kho/ }));
    expect(await screen.findByText(/Gọi trước/)).toBeTruthy();
  });
});

function Pages() {
  const [view, setView] = useState<KnowledgeView>(KNOWLEDGE_LIST);
  return <KnowledgeScreen view={view} onOpen={setView} />;
}

describe('the store', () => {
  it('drops the answer to a question that was stopped, also when another one waits', async () => {
    const store = new KnowledgeStore();
    const first = later();
    const second = later();
    void store.ask('kho', 'một');
    store.stop('kho');
    expect(first.cancel).toHaveBeenCalled();
    void store.ask('kho', 'hai');
    first.tell(reply('Trả lời cho câu một [1]'));
    await new Promise((done) => setTimeout(done));
    expect(store.state.exchanges.kho?.map(({ question, outcome }) => [question, outcome.status])).toEqual([['hai', 'running'], ['một', 'stopped']]);
    second.tell(reply('Trả lời cho câu hai [1]'));
    await waitFor(() => expect(store.state.exchanges.kho?.[0]?.outcome).toMatchObject({ status: 'done', reply: { text: 'Trả lời cho câu hai [1]' } }));
  });

  it('forgets the questions of a set that is deleted', async () => {
    const store = new KnowledgeStore();
    const { tell, cancel } = later();
    vi.mocked(Service.Delete).mockImplementation(() => answer(true));
    void store.ask('kho', 'một');
    await store.remove('kho');
    expect(cancel).toHaveBeenCalled();
    tell(reply('Muộn [1]'));
    await new Promise((done) => setTimeout(done));
    expect(store.state.exchanges.kho).toBeUndefined();
  });
});

describe('found words', () => {
  const found = (text: string, search: string) => markWords(text, search).filter((part) => part.found).map((part) => part.text);
  it('marks neighbours together, whatever the accents', () => {
    expect(found('Gọi khách xác nhận ĐỊA CHỈ trước', 'xac nhan dia chi')).toEqual(['xác nhận ĐỊA CHỈ']);
    expect(found('Gọi khách và xe', 'khách và kho')).toEqual(['khách và']);
    expect(found('Anh nhân viên xác nhận', 'xac nhan')).toEqual(['xác nhận']);
    expect(found('Có một nhân viên', 'xác nhận')).toEqual(['nhân']);
    expect(found('Tổng cộng: 24.500.000 đ', '24.500.000')).toEqual(['24.500.000']);
  });
  it('loses nothing of the text, and shortens it around the best place', () => {
    const text = `${'mở đầu dài dòng '.repeat(20)}gọi khách xác nhận địa chỉ rồi ${'đi giao '.repeat(60)}`;
    const parts = markWords(text, 'xác nhận địa chỉ');
    expect(parts.map((part) => part.text).join('')).toBe(text);
    const short = shortened(parts).map((part) => part.text).join('');
    expect(short).toContain('khách xác nhận địa chỉ rồi');
    expect(short.length).toBeLessThan(300);
    expect(short.startsWith('… ') && short.endsWith(' …')).toBe(true);
  });
});

it('tells what became of the chosen documents', () => {
  const sources = [new Source({ id: 'a' }), new Source({ id: 'b' }), new Source({ id: 'c', error: 'file_damaged' })];
  expect(tellAdded(new Added({ sources, known: ['x'] }))).toBe('Đã thêm 2 tài liệu. 1 tài liệu đã có sẵn trong bộ. 1 tài liệu chưa đọc được.');
});
