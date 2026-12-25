import { act, fireEvent, render, screen } from '@testing-library/react';
import * as Service from '../../api/localai/internal/api/reportsservice';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { jobOn, JOB_GROUPS } from '../start/jobs';
import type { Card, Draft, Opened, Page, Query } from './report-api';
import { DraftStore } from './editor/draft-store';
import { ReportFrame } from './report-frame';
import { ReportsStore } from './reports-store';
import { SessionStore } from './session-store';

vi.mock('../../api/localai/internal/api/reportsservice');

const card = { id: 'kinh-doanh', name: 'Kết quả kinh doanh' } as Card;
const opened = (more = {}) => ({ session: 's1', template: card, sample: false, ready: true, ...more }) as Opened;
const page = (more = {}) => ({ html: '<p></p>', remark: 'none', empty: null, ...more }) as Page;
const answer = <T,>(data: T) => Promise.resolve({ ok: true, data, error: null }) as never;
const go = vi.mocked(Service);
const settle = () => act(async () => { await new Promise((done) => setTimeout(done)); });
const lastQuery = () => go.View.mock.lastCall?.[1] as Query;

beforeEach(() => {
  vi.resetAllMocks();
  go.View.mockImplementation(() => answer(page()));
  go.WriteRemark.mockImplementation(() => answer(true));
  go.StopRemark.mockImplementation(() => answer(true));
  go.Close.mockImplementation(() => answer(true));
});

describe('the remark of a report', () => {
  const written = async () => {
    const session = new SessionStore();
    session.open(opened());
    await session.show();
    await settle();
    go.View.mockImplementation(() => answer(page({ remark: 'ready' })));
    session.onRemark({ session: 's1', state: 'done', code: '' });
    await settle();
    go.View.mockImplementation(() => answer(page()));
    return session;
  };

  it('is written once by itself', async () => {
    const session = await written();
    expect(session.state.remark).toBe('ready');
    expect(go.WriteRemark).toHaveBeenCalledTimes(1);
  });
  it('hides after a change and is not written again until asked', async () => {
    const session = await written();
    session.change({ period: 'this_year' });
    await settle();
    expect(session.state).toMatchObject({ remark: 'hidden', outdated: true });
    expect(go.WriteRemark).toHaveBeenCalledTimes(1);
    await session.write();
    expect(go.WriteRemark).toHaveBeenCalledTimes(2);
  });
  it('is not written about invented numbers', async () => {
    const session = new SessionStore();
    session.open(opened({ sample: true }));
    await session.show();
    await settle();
    expect(go.WriteRemark).not.toHaveBeenCalled();
  });
  it('is stopped by a change, and a late answer does nothing', async () => {
    const session = new SessionStore();
    session.open(opened());
    await session.show();
    session.change({ compare: 'none' });
    await settle();
    expect(go.StopRemark).toHaveBeenCalledWith('s1');
    session.onRemark({ session: 's1', state: 'failed', code: 'no_memory' });
    expect(session.state.remark).toBe('hidden');
  });
  it('never waits for words that did not come', async () => {
    const session = new SessionStore();
    session.open(opened());
    await session.show();
    session.onRemark({ session: 's1', state: 'done', code: '' });
    await settle();
    expect(session.state.remark).toBe('hidden');
  });
});

it('one value alone stands before what was chosen, and gives it back', async () => {
  const session = new SessionStore();
  session.open(opened());
  session.change({ where: { staff: ['An', 'Bình'], branch: ['Quận 1'] } });
  session.change({ only: { role: 'staff', value: 'Chi' } });
  expect(lastQuery().where).toEqual({ staff: ['Chi'], branch: ['Quận 1'] });
  session.change({ only: null });
  expect(lastQuery().where).toEqual({ staff: ['An', 'Bình'], branch: ['Quận 1'] });
  await settle();
});

it('only the newest page counts', async () => {
  const session = new SessionStore();
  session.open(opened({ sample: true }));
  let late: (value: unknown) => void = () => {};
  go.View.mockImplementationOnce(() => new Promise((done) => (late = done)) as never).mockImplementationOnce(() => answer(page({ html: 'new' })));
  void session.show();
  await session.show();
  late({ ok: true, data: page({ html: 'old' }), error: null });
  await settle();
  expect(session.state.page?.html).toBe('new');
});

it('a cancelled dialog leaves everything as it was', async () => {
  const store = new ReportsStore();
  store.use(card);
  go.Pick.mockImplementation(() => answer(null));
  await store.pick(card);
  expect(store.state.view).toEqual({ name: 'file', template: card });
  expect(store.session.state.opened).toBeNull();
});

it('the open file goes on with another template', async () => {
  const store = new ReportsStore();
  store.session.open(opened({ session: 's1', template: card }));
  const other = { ...card, id: 'bang-bat-ky' };
  go.Switch.mockImplementation(() => answer(opened({ session: 's1', template: other })));
  await store.switchTo(other);
  expect(go.Switch).toHaveBeenCalledWith('s1', 'bang-bat-ky');
  expect(go.Close).not.toHaveBeenCalled();
  expect(store.state.view).toEqual({ name: 'file', template: other });
});

it('a second table gets its own file and columns, and a cancelled dialog changes nothing', async () => {
  const session = new SessionStore();
  session.open(opened({ rows: 1 }));
  go.PickMore.mockImplementation(() => answer(null));
  await session.pickMore('previous');
  expect(session.state.opened?.rows).toBe(1);
  go.Assign.mockImplementation(() => answer(opened({ rows: 2 })));
  await session.assign({ amount: 'Tiền' }, true, 'previous');
  expect(go.Assign).toHaveBeenCalledWith('s1', 'previous', { amount: 'Tiền' }, true);
  await session.assign({ amount: 'Tiền' }, false);
  expect(go.Assign).toHaveBeenLastCalledWith('s1', '', { amount: 'Tiền' }, false);
  expect(session.state.opened?.rows).toBe(2);
});

it('a page is shown in a frame that runs no script, and a pressed value is told', () => {
  const onOnly = vi.fn();
  render(<ReportFrame html="<p></p>" title="Trang" onOnly={onOnly} />);
  const frame = screen.getByTitle<HTMLIFrameElement>('Trang');
  expect(frame.getAttribute('sandbox')).toBe('allow-same-origin');
  const inside = frame.contentDocument;
  if (!inside) throw new Error('no page');
  inside.body.innerHTML = '<a data-only="staff:Ca 1: sáng">x</a>';
  fireEvent.load(frame);
  fireEvent.click(inside.querySelector('a') as Element);
  expect(onOnly).toHaveBeenCalledWith('staff', 'Ca 1: sáng');
});

describe('the cards of the start page', () => {
  const jobs = JOB_GROUPS.flatMap(({ jobs: all }) => all);
  const find = (id: string) => jobs.find((job) => job.id === id) ?? jobs[0]!;
  it('open what can be done today', () => {
    expect(find('report').opens).toBe('reports');
    expect(find('proofread').opens).toBe('proofread');
  });
  it('read photos with the system on a Mac and with a model elsewhere', () => {
    expect(jobOn('darwin', find('scan')).steps[0]?.by).toBe('macos');
    expect(jobOn('linux', find('scan')).steps[0]?.by).toBe('ocr');
  });
});

describe('a template that is being changed', () => {
  const block = (id: string) => ({ id, kind: 'chart', missing: '' });
  const draft = (...ids: string[]) => ({ id: 'd1', blocks: ids.map(block), proposal: null }) as unknown as Draft;
  const editing = () => new DraftStore(draft('b1', 'b2'), new SessionStore());

  it('sends two quick changes one after the other', async () => {
    const store = editing();
    let first: (value: unknown) => void = () => {};
    go.Change.mockImplementationOnce(() => new Promise((done) => (first = done)) as never).mockImplementation(() => answer(draft('b2', 'b1')));
    const both = [store.change({ op: 'hide', block: 'b1', value: '', to: 0 }), store.change({ op: 'move', block: 'b1', value: '', to: 1 })];
    await settle();
    expect(go.Change).toHaveBeenCalledTimes(1);
    first({ ok: true, data: draft('b1', 'b2'), error: null });
    await Promise.all(both);
    expect(store.state.draft.blocks.map(({ id }) => id)).toEqual(['b2', 'b1']);
  });
  it('goes to a part that was added', async () => {
    const store = editing();
    go.Change.mockImplementation(() => answer(draft('b1', 'b3', 'b2')));
    await store.change({ op: 'add', block: 'b1', value: '', to: 0 });
    expect(store.state.chosen).toBe('b3');
  });
  it('shows what the assistant made, also when the stop came too late', async () => {
    const waiting = { ...draft('b1', 'b2'), proposal: { text: 'Đổi thành cột', changes: ['Doanh thu: cột'] } };
    go.Ask.mockImplementation(() => answer(true));
    go.StopAsk.mockImplementation(() => answer(true));
    go.Current.mockImplementation(() => answer(waiting));
    for (const stopped of [false, true]) {
      const store = editing();
      await store.ask('đổi thành cột');
      if (stopped) store.stopAsking();
      store.onAssistant({ draft: 'd1', state: 'done', text: 'xong', code: '' });
      await settle();
      expect(store.state).toMatchObject({ asking: false, said: stopped ? '' : 'xong', draft: { proposal: { text: 'Đổi thành cột' } } });
    }
  });
  it('says nothing of the assistant after it was stopped', async () => {
    const store = editing();
    go.Ask.mockImplementation(() => answer(true));
    go.StopAsk.mockImplementation(() => answer(true));
    await store.ask('đổi thành cột');
    expect(go.Ask).toHaveBeenCalledWith('d1', 'b1', 'đổi thành cột');
    store.stopAsking();
    store.onAssistant({ draft: 'd1', state: 'done', text: 'xong', code: '' });
    expect(store.state).toMatchObject({ asking: false, said: '' });
  });
});
