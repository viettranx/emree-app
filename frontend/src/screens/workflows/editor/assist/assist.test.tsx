import { act, createEvent, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import kinds from '../../../../../tools/fake-manifests.json?raw';
import { WorkflowView } from '../../../../api/localai/internal/api';
import * as Service from '../../../../api/localai/internal/api/workflowservice';
import { Manifest, Setting } from '../../../../api/localai/internal/flow';
import { Answer, State } from '../../../../api/localai/internal/flow/assist';
import { ModelsProvider } from '../../../models/models-context';
import { byKind, type Graph } from '../../graph';
import { EditorContext } from '../editor-context';
import { EditorStore, shownDrawing, shownGraph } from '../editor-store';
import { joinChanges } from '../preview';
import { AssistBox } from './assist-box';
import { AssistContext } from './assist-context';
import { AssistStore, turnsOf } from './assist-store';
import { tellSetting } from './tell-setting';

vi.mock('../../../../api/localai/internal/api/workflowservice');

const manifests = byKind(JSON.parse(kinds).map((one: unknown) => Manifest.createFrom(one)));
const GRAPH: Graph = {
  format: 1, id: 'w', rev: 3, name: 'Thử',
  nodes: [{ id: 'a', type: 'in.text@1', pos: [0, 0] }, { id: 'fix', type: 'ai.fix@1', pos: [300, 40] }, { id: 'out', type: 'out.show@1', pos: [600, 0] }],
  edges: ['a.t>fix.t', 'fix.o>out.v'],
};
/** Takes "fix" away and adds "ask". */
const DRAFT: Graph = { ...GRAPH, rev: 1, nodes: [{ id: 'a', type: 'in.text@1', pos: [0, 0] }, { id: 'out', type: 'out.show@1', title: 'Kết quả mới', pos: [600, 0] }, { id: 'ask', type: 'ai.ask@1', pos: [300, 200] }], edges: ['a.t>out.v'] };
const CHANGES = [{ kind: 'add', node: 'ask', name: 'Hỏi' }, { kind: 'remove', node: 'fix', name: 'Soát' }, { kind: 'change', node: 'out', name: 'Kết quả mới', settings: [{ setting: 'title', title_vi: 'Tên', before: null, after: 'Kết quả mới' }] }].map((one) => ({ settings: [], wired: false, ...one }));
const ok = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const told = (n: number, state: State, more: object = {}) => Answer.createFrom({ id: 'one', workflow: 'w', n, state, ...more });
const done = (n: number, more: object = {}) => told(n, State.Done, { text: 'Xong', draft: DRAFT, changes: CHANGES, ...more });

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(Service.AskAssistant).mockImplementation(() => ok('one'));
  vi.mocked(Service.StopAssistant).mockImplementation(() => ok(true));
  vi.mocked(Service.AssistantAnswer).mockImplementation(() => ok(null));
  vi.mocked(Service.Save).mockImplementation((graph: Graph) => ok(WorkflowView.createFrom({ source: 'mine', graph: { ...graph, rev: graph.rev + 1 }, problems: [], pinned: [] })));
});

function make(source = 'mine') {
  const editor = new EditorStore(WorkflowView.createFrom({ source, graph: GRAPH, problems: [], pinned: [] }), manifests);
  const assist = new AssistStore('w');
  const leave = assist.attach(editor);
  return { editor, assist, leave };
}
async function asked(source?: string) {
  const made = make(source);
  await made.assist.ask('Sửa giúp', []);
  return made;
}

describe('a draft', () => {
  it('locks the canvas from the question on, also for undo', async () => {
    const { editor, assist } = make();
    editor.edit((graph) => ({ ...graph, name: 'Tên khác' }));
    void assist.ask('Sửa giúp', []);
    expect(editor.state.locked).toBe(true);
    editor.edit((graph) => ({ ...graph, name: 'Không được' }));
    editor.undo();
    editor.select(['a']);
    editor.removeSelected();
    expect(editor.graph).toMatchObject({ name: 'Tên khác', nodes: GRAPH.nodes });
    editor.close();
  });

  it('is shown with what it takes away, and is not stored', async () => {
    const { editor, assist } = await asked();
    editor.edit(() => GRAPH);
    assist.onAnswer(done(1));
    expect(shownGraph(editor.state).nodes.find(({ id }) => id === 'fix')?.pos).toEqual([300, 40]);
    expect(shownDrawing(editor.state).cards.fix?.title).toBe('Soát lại chữ');
    expect(editor.state.preview).toMatchObject({ marks: { ask: 'add', fix: 'remove', out: 'change' }, wires: { 'a.t>out.v': 'add', 'a.t>fix.t': 'remove', 'fix.o>out.v': 'remove' } });
    expect(editor.graph).toEqual(GRAPH);
    await editor.flush();
    expect(Service.Save).not.toHaveBeenCalled();
  });

  it('goes in as one step, keeps the number of the stored version, and one undo takes all of it back', async () => {
    const { editor, assist } = await asked();
    assist.onAnswer(done(1));
    assist.take();
    expect(editor.state).toMatchObject({ locked: false, preview: null });
    expect(editor.state.history.past).toHaveLength(1);
    expect(editor.graph).toMatchObject({ id: 'w', rev: 3, nodes: DRAFT.nodes, edges: DRAFT.edges });
    await editor.flush();
    expect(Service.Save).toHaveBeenCalledTimes(1);
    editor.undo();
    expect(editor.graph.nodes).toEqual(GRAPH.nodes);
    editor.close();
  });

  it('changes nothing when it is dropped, and chooses no node that is gone', async () => {
    const { editor, assist } = await asked();
    assist.onAnswer(done(1));
    editor.select(['ask']);
    assist.drop();
    expect(editor.state).toMatchObject({ locked: false, preview: null, nodes: [], history: { past: [] } });
  });

  it('stays when a later question changes nothing, and is worked on further', async () => {
    const { editor, assist } = await asked();
    assist.onAnswer(done(1));
    vi.mocked(Service.AskAssistant).mockImplementation(() => ok('two'));
    await assist.ask('Ô này làm gì?', ['fix', 'ask']);
    expect(vi.mocked(Service.AskAssistant).mock.lastCall?.[0]).toMatchObject({ graph: { rev: 3, nodes: DRAFT.nodes }, about: ['ask'], turns: [{ person: true, text: 'Sửa giúp' }, { person: false, text: 'Xong' }] });
    assist.onAnswer(told(1, State.Done, { id: 'two', text: 'Nó hỏi mô hình.' }));
    expect(assist.state.proposal?.changes).toHaveLength(3);
    expect(editor.state.locked).toBe(true);
  });
});

describe('the events of an answer', () => {
  it('count only when they are newer and belong to this answer', async () => {
    const { assist } = await asked();
    assist.onAnswer(told(2, State.Working, { text: 'Hai' }));
    assist.onAnswer(told(1, State.Working, { text: 'Một' }));
    assist.onAnswer(told(9, State.Done, { id: 'old', text: 'Cũ' }));
    assist.onAnswer(told(9, State.Done, { workflow: 'other', text: 'Khác' }));
    expect(assist.state.live?.text).toBe('Hai');
  });

  it('are not lost when they come before the id', async () => {
    const { assist } = make();
    const going = assist.ask('Sửa giúp', []);
    assist.onAnswer(told(1, State.Done, { text: 'Nhanh', steps: null, choices: null }));
    await going;
    expect(assist.state).toMatchObject({ live: null, said: [{ kind: 'person' }, { kind: 'answer', answer: { text: 'Nhanh', steps: [] } }] });
  });

  it('are ignored after a stop, which frees the canvas at once', async () => {
    const { editor, assist } = await asked();
    assist.stop();
    expect(Service.StopAssistant).toHaveBeenCalledWith('one');
    assist.onAnswer(done(5));
    expect(assist.state).toMatchObject({ live: null, proposal: null });
    expect(editor.state.locked).toBe(false);
  });

  it('stop with the editor, also when the id is not known yet', async () => {
    const { assist, leave } = make();
    const going = assist.ask('Sửa giúp', []);
    leave();
    await going;
    expect(Service.StopAssistant).toHaveBeenCalledWith('one');
  });

  it('go on after the page was loaded again', async () => {
    vi.mocked(Service.AssistantAnswer).mockImplementation(() => ok(told(4, State.Working, { text: 'Đang' })));
    const { editor, assist } = make();
    await vi.waitFor(() => expect(assist.state.open).toBe(true));
    expect(editor.state.locked).toBe(true);
    assist.onAnswer(told(5, State.Done, { text: 'Xong' }));
    expect(editor.state.locked).toBe(false);
  });

  it('give a refusal as an answer that can be asked again', async () => {
    vi.mocked(Service.AskAssistant).mockResolvedValueOnce({ ok: false, data: '', error: { code: 'no_model', message_vi: 'Chưa có' } } as never);
    const { assist } = await asked();
    expect(assist.state.said.at(-1)).toMatchObject({ answer: { state: State.Failed, failure: { code: 'no_model' } } });
    assist.again();
    expect(assist.state.said).toHaveLength(1);
  });
});

describe('what is told', () => {
  it('joins two rounds of changes as seen from the workflow', () => {
    const one = (kind: string, node: string, settings: object[] = []) => ({ kind, node, name: node, wired: false, settings: settings as never });
    const value = (before: unknown, after: unknown) => ({ setting: 'x', title_vi: 'X', before, after });
    expect(joinChanges([one('add', 'a'), one('change', 'b', [value(1, 2)]), one('change', 'c', [value(1, 2)])], [one('remove', 'a'), one('change', 'b', [value(2, 3)]), one('change', 'c', [value(2, 1)])])).toEqual([one('change', 'b', [value(1, 3)])]);
  });

  it('says a setting in words', () => {
    const setting = (control: string, more = {}) => Setting.createFrom({ id: 'x', title_vi: 'X', control, options: [{ id: 'en', title_vi: 'Tiếng Anh' }, { id: 'vi', title_vi: 'Tiếng Việt' }], default: 'vi', ...more });
    const tell = (control: string, value: unknown, more = {}) => tellSetting(setting(control, more), value, (id) => `<${id}>`);
    expect(tell('select', 'en')).toBe('Tiếng Anh');
    expect(tell('select', null)).toBe('Tiếng Việt');
    expect(tell('multi', ['en', 'vi'])).toBe('Tiếng Anh, Tiếng Việt');
    expect(tell('toggle', false)).toBe('Không');
    expect(tell('model', 'm')).toBe('<m>');
    expect(tell('prompt', [{ text: 'Chào ' }, { var: 'v', label: 'Tên' }])).toBe('Chào [Tên]');
    expect(tell('pairs', [{ from: 'a', to: 'b' }])).toBe('a → b');
    expect(tell('number', 1500, { unit_vi: 'MB' })).toBe('1.500 MB');
  });

  it('leaves questions out that got no words back', () => {
    expect(turnsOf([{ kind: 'person', text: 'Một', about: [] }, { kind: 'answer', answer: told(1, State.Failed) }, { kind: 'person', text: 'Hai', about: [] }, { kind: 'answer', answer: told(1, State.Done, { text: 'Phần nào?', choices: [{ text: 'Cả hai', hint: '' }] }) }]).map(({ text }) => text)).toEqual(['Hai', 'Phần nào?\n- Cả hai']);
  });
});

describe('the message box', () => {
  const show = () => {
    const made = make();
    render(<ModelsProvider><EditorContext value={made.editor}><AssistContext value={made.assist}><AssistBox onSent={() => {}} /></AssistContext></EditorContext></ModelsProvider>);
    const field = screen.getByRole('textbox', { name: 'Nói điều bạn muốn đổi' });
    const type = (text: string) => { field.textContent = text; fireEvent.input(field); };
    return { ...made, field, type };
  };

  it('does not send while a Vietnamese word is composed, and keeps its letters', async () => {
    const { field, type } = show();
    fireEvent.compositionStart(field);
    type('Dịch sang tiêng');
    fireEvent.keyDown(field, { key: 'Enter', isComposing: true });
    fireEvent.keyDown(field, { key: 'Enter', keyCode: 229 });
    expect(Service.AskAssistant).not.toHaveBeenCalled();
    type('Dịch sang tiếng Anh');
    fireEvent.compositionEnd(field);
    fireEvent.keyDown(field, { key: 'Enter', shiftKey: true });
    expect(Service.AskAssistant).not.toHaveBeenCalled();
    await act(async () => void fireEvent.keyDown(field, { key: 'Enter' }));
    expect(vi.mocked(Service.AskAssistant).mock.lastCall?.[0].text).toBe('Dịch sang tiếng Anh');
    expect(field.textContent).toBe('');
  });

  it('asks about the chosen node once', async () => {
    const { editor, field, type } = show();
    act(() => editor.select(['fix']));
    expect(screen.getByText('Về ô: Soát lại chữ')).toBeTruthy();
    type('Bỏ ô này');
    const enter = createEvent.keyDown(field, { key: 'Enter' });
    await act(async () => void fireEvent(field, enter));
    expect(vi.mocked(Service.AskAssistant).mock.lastCall?.[0].about).toEqual(['fix']);
    expect(screen.queryByText(/^Về ô/)).toBeNull();
  });
});
