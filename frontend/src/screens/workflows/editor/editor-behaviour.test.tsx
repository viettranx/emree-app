import { act, fireEvent, render, screen } from '@testing-library/react';
import { useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import kinds from '../../../../tools/fake-manifests.json?raw';
import { WorkflowView } from '../../../api/localai/internal/api';
import * as Service from '../../../api/localai/internal/api/workflowservice';
import { Manifest } from '../../../api/localai/internal/flow';
import { ToastProvider } from '../../../components/toast';
import { byKind } from '../graph';
import type { Segment } from '../setting-values';
import { addNode } from './edit-graph';
import { EditorContext } from './editor-context';
import { EditorStore } from './editor-store';
import { PromptField } from './prompt-field';
import { MiniMixed } from './small-inputs';
import { useEditorKeys } from './use-editor-keys';

vi.mock('../../../api/localai/internal/api/workflowservice');

const manifests = byKind(JSON.parse(kinds).map((one: unknown) => Manifest.createFrom(one)));
const view = (rev = 1, more = {}) => WorkflowView.createFrom({ source: 'mine', graph: { format: 1, id: 'w', rev, name: 'Thử', nodes: [{ id: 'a', type: 'in.text@1', pos: [0, 0] }], edges: [] }, form: [], results: [], problems: [], pinned: [], ...more });
const made = (more = {}) => new EditorStore(view(1, more), manifests);
const rename = (store: EditorStore, name: string) => store.edit((graph) => ({ ...graph, name }));

describe('storing by itself', () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it('stores once after a few quick changes, with the newest number', async () => {
    vi.mocked(Service.Save).mockReset().mockResolvedValueOnce({ ok: true, data: view(2), error: null }).mockResolvedValue({ ok: true, data: view(3), error: null });
    const store = made();
    rename(store, 'Một');
    rename(store, 'Hai');
    await vi.advanceTimersByTimeAsync(1000);
    expect(Service.Save).toHaveBeenCalledTimes(1);
    expect(vi.mocked(Service.Save).mock.calls[0]?.[0]).toMatchObject({ name: 'Hai', rev: 1 });
    rename(store, 'Ba');
    await vi.advanceTimersByTimeAsync(1000);
    expect(vi.mocked(Service.Save).mock.calls[1]?.[0]).toMatchObject({ name: 'Ba', rev: 2 });
    expect(store.state.saving).toBe('saved');
  });

  it('keeps the changes and says so when somebody else stored first', async () => {
    vi.mocked(Service.Save).mockReset().mockResolvedValue({ ok: false, data: null, error: { code: 'workflow_conflict', message_vi: 'Vừa được sửa' } });
    const store = made();
    rename(store, 'Của tôi');
    expect(await store.flush()).toBe(false);
    expect(store.state).toMatchObject({ saving: 'conflict', refused: 'Vừa được sửa' });
    expect(store.graph.name).toBe('Của tôi');
  });

  it('never changes a built-in workflow', () => {
    const store = made({ source: 'builtin' });
    rename(store, 'Khác');
    expect(store.graph.name).toBe('Thử');
  });
});

describe('keys', () => {
  function Keys() {
    useEditorKeys();
    return <><input aria-label="ô" /><button type="button">nút</button></>;
  }
  const show = () => {
    vi.mocked(Service.Save).mockResolvedValue({ ok: true, data: view(2), error: null });
    const store = made();
    render(<ToastProvider><EditorContext value={store}><Keys /></EditorContext></ToastProvider>);
    act(() => store.select(['a']));
    return store;
  };

  it('do nothing while something is typed or composed', () => {
    const store = show();
    fireEvent.keyDown(screen.getByLabelText('ô'), { key: 'Backspace' });
    fireEvent.keyDown(screen.getByText('nút'), { key: 'Backspace', isComposing: true });
    fireEvent.keyDown(screen.getByText('nút'), { key: 'Backspace', keyCode: 229 });
    expect(store.graph.nodes).toHaveLength(1);
    store.close();
  });

  it('take the chosen node away and bring it back', () => {
    const store = show();
    const button = screen.getByText('nút');
    fireEvent.keyDown(button, { key: 'Backspace' });
    expect(store.graph.nodes).toHaveLength(0);
    fireEvent.keyDown(button, { key: 'z', metaKey: true });
    expect(store.graph.nodes).toHaveLength(1);
    fireEvent.keyDown(button, { key: 'z', metaKey: true, shiftKey: true });
    expect(store.graph.nodes).toHaveLength(0);
    store.close();
  });
});

describe('a text with places', () => {
  const seen = vi.fn<(pieces: Segment[]) => void>();
  function Field({ start }: { start: unknown }) {
    const [value, setValue] = useState(start);
    return <PromptField label="Lời dặn" value={value} readOnly={false} inserts={[]} onChange={(next) => { seen(next); setValue(next); }} />;
  }

  it('shows words from a file as words, and keeps the places when text is typed', () => {
    render(<Field start={[{ text: 'Chào <img src=x> ' }, { var: 'v_1', label: '<b>Tên</b>' }]} />);
    const box = screen.getByRole('textbox', { name: 'Lời dặn' });
    expect(box.querySelector('img, b')).toBeNull();
    expect(box.textContent).toBe('Chào <img src=x> <b>Tên</b>');
    box.append(document.createTextNode(' nhé'));
    fireEvent.input(box);
    expect(seen).toHaveBeenLastCalledWith([{ text: 'Chào <img src=x> ' }, { var: 'v_1', label: '<b>Tên</b>' }, { text: ' nhé' }]);
  });

  it('does not touch the text while letters are composed', () => {
    render(<Field start={[{ text: 'a' }]} />);
    const box = screen.getByRole('textbox', { name: 'Lời dặn' });
    const node = box.firstChild;
    fireEvent.compositionStart(box);
    if (node) node.textContent = 'aă';
    fireEvent.input(box);
    expect(box.firstChild).toBe(node);
    fireEvent.compositionEnd(box);
    expect(box.firstChild).toBe(node);
    expect(seen).toHaveBeenLastCalledWith([{ text: 'aă' }]);
  });
});

describe('a box for a text or a number', () => {
  it('sends a number for what is typed as one, and leaves the letters as they are typed', () => {
    const sent = vi.fn<(value: string | number) => void>();
    function Box() {
      const [value, setValue] = useState<string | number>('');
      return <MiniMixed label="Giá trị" value={value} onChange={(next) => { sent(next); setValue(next); }} />;
    }
    render(<Box />);
    const input = screen.getByLabelText<HTMLInputElement>('Giá trị');
    for (const [typed, meant] of [['1250', 1250], ['1.250.000', 1_250_000], ['1,', 1], ['Đơn giá', 'Đơn giá'], ['007', '007']] as const) {
      fireEvent.change(input, { target: { value: typed } });
      expect(sent).toHaveBeenLastCalledWith(meant);
      expect(input.value).toBe(typed);
    }
  });
});

it('gives a new node an id of its own', () => {
  const store = made();
  const kind = manifests['in.text'];
  const added = kind && addNode(store.graph, kind, [0, 0]);
  expect(added?.graph.nodes.map(({ id }) => id)).toHaveLength(2);
  expect(added?.id).not.toBe('a');
});
