import { WorkflowService } from '../../../../api/localai/internal/api';
import type { Problem } from '../../../../api/localai/internal/flow';
import { Answer, Failure, Question, State, Turn, type Change } from '../../../../api/localai/internal/flow/assist';
import { CallError, messageOf, unwrap } from '../../../../lib/call';
import { Store } from '../../../../lib/store';
import type { Draft } from '../../../chat/draft';
import { readGraph, type Graph } from '../../graph';
import type { EditorStore } from '../editor-store';
import { joinChanges, previewOf, type Preview } from '../preview';

/** A finished draft that waits for the person. `fresh`: there was nothing on the canvas before. */
export type Proposal = { graph: Graph; changes: Change[]; problems: Problem[]; fresh: boolean };
/** One thing in the conversation. `own`: the draft of a built-in workflow became a workflow of the person. */
export type Said =
  | { kind: 'person'; text: string; about: string[] }
  | { kind: 'answer'; answer: Answer }
  | { kind: 'taken'; draft: Proposal; own: boolean }
  | { kind: 'dropped' };
export type AssistState = { open: boolean; said: Said[]; /** The answer that is being made. */ live: Answer | null; proposal: Proposal | null };

const stopAnswer = (id: string) => void unwrap(WorkflowService.StopAssistant(id), false).catch(() => undefined);

/** What was said, for the model. Choices belong to the question they came with; what got no words back is left out, because models do not understand two questions in a row. */
export function turnsOf(said: readonly Said[]): Turn[] {
  const turns: Turn[] = [];
  let asked = '';
  for (const one of said) {
    if (one.kind === 'person') asked = one.text;
    if (one.kind !== 'answer' || !one.answer.text || !asked) continue;
    const choices = one.answer.choices.map(({ text }) => `\n- ${text}`).join('');
    turns.push(new Turn({ person: true, text: asked }), new Turn({ person: false, text: one.answer.text + choices }));
    asked = '';
  }
  return turns;
}

/** The conversation beside the canvas. It lives as long as the editor is open, and holds the canvas while a draft is made or waits. */
export class AssistStore extends Store<AssistState> {
  /** What is typed and not sent. The field owns it while the panel is open. */
  typed: Draft = [];
  private editor: EditorStore | null = null;
  private asked = 0;
  /** Answers that were told of before their id was known. */
  private early: Map<string, Answer> | null = null;
  private drawn = '';
  private preview: Preview | null = null;

  /** `said`: a conversation that goes on here; the panel is then open. */
  constructor(private readonly workflow: string, said?: Said[]) {
    super({ open: said !== undefined, said: said ?? [], live: null, proposal: null });
  }

  protected override set(change: Partial<AssistState>) {
    super.set(change);
    this.show();
  }

  /** Holds the canvas and draws the draft on it. */
  private show() {
    const { live, proposal } = this.state;
    if (!this.editor) return;
    const { graph: now, manifests } = this.editor;
    const draft: Omit<Proposal, 'fresh'> | null = live?.draft ? { graph: readGraph(live.draft), changes: joinChanges(proposal?.changes ?? [], live.changes), problems: live.problems } : proposal;
    // Words come many times a second, the draft changes a few times in all.
    const key = draft ? JSON.stringify([draft.graph, draft.changes, draft.problems]) : '';
    if (key !== this.drawn) this.preview = draft && previewOf(now, draft.graph, draft.changes, draft.problems, manifests);
    this.drawn = key;
    this.editor.hold(live !== null || proposal !== null, this.preview);
  }

  /** Begins to work with an editor. Returns how to end that: an answer is stopped, a draft is gone. */
  attach = (editor: EditorStore) => {
    this.editor = editor;
    void this.goOn(editor);
    return () => {
      this.stop();
      this.set({ proposal: null });
      this.editor = null;
    };
  };

  /** Takes up an answer that is still being made, after the page was loaded again. */
  private async goOn(editor: EditorStore) {
    this.early ??= new Map();
    const answer = await unwrap(WorkflowService.AssistantAnswer(this.workflow), null).catch(() => null);
    if (this.state.live || this.editor !== editor) return;
    if (answer?.state === State.Working && editor.state.history.past.length === 0) {
      this.set({ live: answer, open: true });
      this.catchUp(answer.id);
    }
    this.early = null;
  }

  private catchUp(id: string) {
    const newer = this.early?.get(id);
    this.early = null;
    if (newer) this.onAnswer(newer);
  }

  setOpen = (open: boolean) => this.set({ open });

  /** Asks about what is on the canvas. A draft that waits is worked on further. */
  ask = async (text: string, about: string[]) => {
    const { editor } = this;
    const { said, live, proposal } = this.state;
    if (live || !editor || !text) return;
    const { id: workflow, rev } = editor.graph;
    const graph = { ...(proposal?.graph ?? editor.graph), id: workflow, rev };
    const known = about.filter((id) => graph.nodes.some((node) => node.id === id));
    const mine = ++this.asked;
    this.early ??= new Map();
    this.set({ said: [...said, { kind: 'person', text, about: known }], live: new Answer({ workflow, state: State.Working, n: -1 }) });
    try {
      const id = await unwrap(WorkflowService.AskAssistant(new Question({ graph, turns: turnsOf(said), text, about: known, run: editor.state.run ?? '' })), '');
      if (mine !== this.asked) return stopAnswer(id);
      this.set({ live: this.state.live && new Answer({ ...this.state.live, id }) });
      this.catchUp(id);
    } catch (error) {
      if (mine === this.asked) this.finish(new Answer({ workflow, state: State.Failed, failure: new Failure({ code: error instanceof CallError ? error.code : 'unexpected', message_vi: messageOf(error) }) }));
    }
  };

  /** The same question once more, in place of the answer that failed. */
  again = () => {
    const at = this.state.said.findLastIndex(({ kind }) => kind === 'person');
    const last = this.state.said[at];
    if (this.state.live || last?.kind !== 'person') return;
    this.set({ said: this.state.said.slice(0, at) });
    void this.ask(last.text, last.about);
  };

  onAnswer = (told: Answer) => {
    if (told.workflow !== this.workflow) return;
    const answer = Answer.createFrom({ ...told });
    const { live } = this.state;
    if (!live?.id) {
      if (this.early && (this.early.get(answer.id)?.n ?? -1) < answer.n) this.early.set(answer.id, answer);
      return;
    }
    if (answer.id !== live.id || answer.n <= live.n) return;
    if (answer.state === State.Working) this.set({ live: answer });
    else this.finish(answer);
  };

  private finish(answer: Answer) {
    const { said, proposal } = this.state;
    let next = proposal;
    if (answer.state === State.Done && answer.draft) {
      const changes = joinChanges(proposal?.changes ?? [], answer.changes);
      next = changes.length > 0 ? { graph: readGraph(answer.draft), changes, problems: answer.problems, fresh: this.editor?.graph.nodes.length === 0 } : null;
    }
    this.set({ live: null, said: [...said, { kind: 'answer', answer }], proposal: next });
  }

  /** Does not wait for Go: what it still says about this answer is ignored. */
  stop = () => {
    const { live } = this.state;
    if (!live) return;
    this.asked++;
    if (live.id) stopAnswer(live.id);
    this.finish(new Answer({ ...live, state: State.Stopped, draft: null, changes: [], problems: [] }));
  };

  /** Puts the draft into the workflow, as one change that can be undone. */
  take = () => {
    const { proposal, live, said } = this.state;
    const { editor } = this;
    if (!proposal || live || !editor) return;
    const { id, rev } = editor.graph;
    const draft = { ...proposal, graph: { ...proposal.graph, id, rev } };
    editor.adopt(draft.graph, draft.problems);
    this.set({ proposal: null, said: [...said, { kind: 'taken', draft, own: false }] });
  };

  drop = () => {
    if (this.state.proposal && !this.state.live) this.set({ proposal: null, said: [...this.state.said, { kind: 'dropped' }] });
  };

  /** A new conversation. */
  clear = () => {
    this.stop();
    this.set({ said: [], proposal: null });
  };
}
