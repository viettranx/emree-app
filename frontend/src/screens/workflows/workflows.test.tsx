import { describe, expect, it, vi } from 'vitest';
import * as Service from '../../api/localai/internal/api/workflowservice';
import { FormNode } from '../../api/localai/internal/api';
import { RunView } from '../../api/localai/internal/flow';
import { readField, shownValue, toForm } from './form-values';
import { canResume } from './run-states';
import { isShown, readSegments, withValue } from './setting-values';
import { Manifest, Setting } from '../../api/localai/internal/flow';
import { WorkflowsStore } from './workflows-store';

vi.mock('../../api/localai/internal/api/workflowservice');

const field = (type: string, settings: object, more = {}) => {
  const found = readField(FormNode.createFrom({ node: type, type: `${type}@1`, settings, endings: [], many: false, max_size: 0, ...more }), 'Tên ô');
  if (!found) throw new Error(`no field for ${type}`);
  return found;
};

describe('the form before a run', () => {
  const text = field('in.text', { name: 'Tên', default: 'Cuộc họp', required: true });
  const choice = field('in.choice', { options: ['Tiếng Việt', 'Tiếng Anh', 7] });
  const yes = field('in.bool', { default: true });
  const files = field('in.files', {}, { many: true, endings: ['.pdf'] });

  it('shows what the workflow has ready until something is typed', () => {
    expect(shownValue(text, {})).toBe('Cuộc họp');
    expect(shownValue(text, { 'in.text': '' })).toBe('');
    expect(shownValue(choice, {})).toBe('Tiếng Việt');
  });
  it('names a field after its node when it has no name', () => expect(files.name).toBe('Tên ô'));
  it('sends what is shown, and leaves out what is empty', () => {
    expect(toForm([text, choice, yes, files], { 'in.bool': false, 'in.files': [] })).toEqual({ 'in.text': 'Cuộc họp', 'in.choice': 'Tiếng Việt', 'in.bool': false });
  });
  it('knows no field for a kind it was not made for', () => expect(readField(FormNode.createFrom({ node: 'x', type: 'in.moon@1', settings: {} }), '')).toBeNull());
});

describe('settings', () => {
  const setting = Setting.createFrom({ id: 'way', title_vi: '', control: 'select', default: 'a' });
  it('stores only what differs from the default', () => {
    expect(withValue(setting, { other: 1 }, 'b')).toEqual({ other: 1, way: 'b' });
    expect(withValue(setting, { other: 1, way: 'b' }, 'a')).toEqual({ other: 1 });
  });
  it('shows a setting only while the one it depends on fits', () => {
    const child = Setting.createFrom({ id: 'more', title_vi: '', control: 'text', show_if: { way: 'b' } });
    const manifest = new Manifest({ type: 'x', settings: [setting, child] });
    expect(isShown(child, manifest, {})).toBe(false);
    expect(isShown(child, manifest, { way: 'b' })).toBe(true);
  });
  it('reads only the known parts of a text from a file', () => {
    expect(readSegments([{ text: 'a', onclick: 'x' }, 'b', { var: 'v_1', label: 3 }])).toEqual([{ text: 'a' }, { var: 'v_1' }]);
  });
});

describe('events of a run', () => {
  const view = (state: string, more = {}) => RunView.createFrom({ id: 'r', workflow: 'w', rev: 1, state, progress: 0, created_at: '', options: {}, nodes: [{ node: 'a', state: 'running', done: 0, failed: 0 }], errors: [], ...more });
  const good = <T,>(data: T) => ({ ok: true, data, error: null });
  const nodeMoved = (done: number, failed = 0) => ({ run: 'r', workflow: 'w', node: 'a', state: 'running', items: 4, done, failed, fraction: done / 4 });

  it('moves the node and the run without asking again', async () => {
    vi.mocked(Service.View).mockResolvedValue(good(view('running')));
    const store = new WorkflowsStore();
    await store.loadView('r');
    store.onNode(nodeMoved(2));
    store.onRun({ run: 'r', workflow: 'w', state: 'running', code: '', progress: 0.5 });
    expect(store.state.views.r?.nodes[0]).toMatchObject({ done: 2, items: 4 });
    expect(store.state.views.r?.progress).toBe(0.5);
    expect(store.state.fractions.r?.a).toBe(0.5);
    expect(Service.View).toHaveBeenCalledTimes(1);
  });

  it('asks for the rest when the run has ended or something failed', async () => {
    vi.mocked(Service.View).mockReset().mockResolvedValue(good(view('running')));
    vi.mocked(Service.Runs).mockResolvedValue(good([]));
    vi.mocked(Service.Questions).mockResolvedValue(good([]));
    const store = new WorkflowsStore();
    await store.loadView('r');
    store.onNode(nodeMoved(1, 1));
    await vi.waitFor(() => expect(Service.View).toHaveBeenCalledTimes(2));
    vi.mocked(Service.View).mockResolvedValue(good(view('done', { code: 'partial' })));
    store.onRun({ run: 'r', workflow: 'w', state: 'done', code: 'partial', progress: 1 });
    await vi.waitFor(() => expect(store.state.views.r?.code).toBe('partial'));
    expect(Service.Questions).toHaveBeenCalled();
  });

  it('goes on only with a run that was cut off or had errors', () => {
    expect([view('interrupted'), view('failed'), view('done', { code: 'partial' }), view('done'), view('cancelled'), view('running')].map(canResume)).toEqual([true, true, true, false, false, false]);
  });
});
