import { WorkflowService, type WorkflowView } from '../../../api/localai/internal/api';
import type { Problem } from '../../../api/localai/internal/flow';
import { CallError, messageOf, unwrap } from '../../../lib/call';
import { Store } from '../../../lib/store';
import { readGraph, readWire, type Graph, type Manifests } from '../graph';
import { must } from '../workflows-store';
import { noteId } from './canvas-nodes';
import { draw, type Drawing } from './cards';
import { removeNodes, removeWires } from './edit-graph';
import { changed, everywhere, newHistory, redone, undone, type History } from './history';
import type { Preview } from './preview';

export type Saving = 'saved' | 'changed' | 'saving' | 'failed' | 'conflict';
export type EditorState = {
  history: History<Graph>;
  drawing: Drawing;
  /** Built-in: it can be looked at, but only a copy can be changed. */
  readOnly: boolean;
  problems: Problem[];
  pinned: string[];
  /** The chosen nodes and wires. */
  nodes: string[];
  wires: string[];
  saving: Saving;
  /** Why it could not be saved. */
  refused: string;
  /** Settings that wait for a wire, by node. */
  plugs: Record<string, string[]>;
  /** The run whose steps are shown on the nodes. */
  run: string | null;
  /** From a question to the assistant until its draft is taken or dropped: nothing can be changed by hand. */
  locked: boolean;
  /** The draft of the assistant, which is drawn in place of the workflow. It is never stored. */
  preview: Preview | null;
};

/** What is on the canvas: the workflow, or the draft in its place. */
export const shownGraph = ({ preview, history }: EditorState): Graph => preview?.graph ?? history.now;
export const shownDrawing = ({ preview, drawing }: EditorState): Drawing => preview?.drawing ?? drawing;
export const shownProblems = ({ preview, problems }: EditorState): Problem[] => preview?.problems ?? problems;
/** Whether it can only be looked at right now. */
export const isFixed = ({ readOnly, locked }: EditorState) => readOnly || locked;

const WAIT_MS = 700;

/** One workflow while it is on the canvas. Every change is stored by itself after a moment, and can be undone. */
export class EditorStore extends Store<EditorState> {
  private edits = 0;
  private stored = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private saves: Promise<boolean> | null = null;

  constructor(view: WorkflowView, readonly manifests: Manifests) {
    const graph = readGraph(view.graph);
    super({
      history: newHistory(graph), drawing: draw(graph, manifests, {}), readOnly: view.source === 'builtin', problems: view.problems ?? [], pinned: view.pinned ?? [],
      nodes: [], wires: [], saving: 'saved', refused: '', plugs: {}, run: null, locked: false, preview: null,
    });
  }

  get graph(): Graph {
    return this.state.history.now;
  }

  /** Every change goes through here. Changes with the same step are undone together. */
  edit = (change: (graph: Graph) => Graph, step = '') => {
    if (isFixed(this.state)) return;
    this.take(changed(this.state.history, change(this.graph), step));
  };
  undo = () => this.take(undone(this.state.history));
  redo = () => this.take(redone(this.state.history));

  private take(history: History<Graph>) {
    if (history === this.state.history || isFixed(this.state)) return;
    const graph = history.now;
    this.edits++;
    this.set({
      history,
      drawing: draw(graph, this.manifests, this.state.plugs, this.state.drawing),
      saving: 'changed',
      ...this.stillChosen(graph),
    });
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.flush(), WAIT_MS);
  }

  private stillChosen(graph: Graph) {
    const here = new Set([...graph.nodes.map(({ id }) => id), ...(graph.notes ?? []).map((_, index) => noteId(index))]);
    return { nodes: this.state.nodes.filter((id) => here.has(id)), wires: this.state.wires.filter((id) => graph.edges.includes(id)) };
  }

  /** Locks the canvas or frees it, and draws a draft in place of the workflow. The workflow itself stays as it is, also for storing. */
  hold = (locked: boolean, preview: Preview | null) => {
    if (locked === this.state.locked && preview === this.state.preview) return;
    this.set({ locked, preview, ...(preview !== this.state.preview && this.stillChosen(preview?.graph ?? this.graph)) });
  };

  /** Puts a draft in as one change, so that one undo takes all of it back. */
  adopt = (draft: Graph, problems: Problem[]) => {
    this.hold(false, null);
    if (this.state.readOnly) return;
    this.edit(() => draft);
    this.set({ problems });
  };

  select = (nodes: string[], wires: string[] = []) => {
    const same = (a: string[], b: string[]) => a.length === b.length && a.every((one) => b.includes(one));
    if (!same(nodes, this.state.nodes) || !same(wires, this.state.wires)) this.set({ nodes, wires });
  };

  removeSelected = () => {
    const { nodes, wires } = this.state;
    const gone = new Set(wires);
    this.edit((graph) => {
      let next = removeNodes(graph, new Set(nodes));
      if (gone.size) next = removeWires(next, gone);
      const notes = next.notes?.filter((_, index) => !nodes.includes(noteId(index)));
      return notes && notes.length !== next.notes?.length ? { ...next, notes } : next;
    });
  };

  /** Opens or closes the port of a setting. Closing also takes the wire away. */
  plug = (node: string, setting: string, open: boolean) => {
    if (isFixed(this.state)) return;
    const others = (this.state.plugs[node] ?? []).filter((one) => one !== setting);
    const plugs = { ...this.state.plugs, [node]: open ? [...others, setting] : others };
    this.set({ plugs, drawing: draw(this.graph, this.manifests, plugs, this.state.drawing) });
    if (!open && this.graph.edges.some((edge) => ((wire) => wire.to === node && wire.in === setting)(readWire(edge)))) {
      this.edit((graph) => ({ ...graph, edges: graph.edges.filter((edge) => ((wire) => wire.to !== node || wire.in !== setting)(readWire(edge))) }));
    }
  };

  show = (run: string | null) => this.set({ run });
  setPinned = (pinned: string[]) => this.set({ pinned });

  /** Stores what is there now. Answers whether everything is stored. */
  flush = (): Promise<boolean> => {
    clearTimeout(this.timer);
    this.saves ??= this.save().finally(() => (this.saves = null));
    return this.saves;
  };

  private async save(): Promise<boolean> {
    while (this.stored !== this.edits) {
      const mine = this.edits;
      this.set({ saving: 'saving' });
      try {
        const view = must(await unwrap(WorkflowService.Save(this.graph), null));
        const { rev } = readGraph(view.graph);
        this.stored = mine;
        this.set({
          history: everywhere(this.state.history, (graph) => ({ ...graph, rev })),
          pinned: view.pinned ?? [], refused: '', saving: this.stored === this.edits ? 'saved' : 'changed',
          // Problems of an older version would jump about under the hands of somebody who goes on typing.
          ...(this.stored === this.edits && { problems: view.problems ?? [] }),
        });
      } catch (error) {
        this.set({ saving: error instanceof CallError && error.code === 'workflow_conflict' ? 'conflict' : 'failed', refused: messageOf(error) });
        return false;
      }
    }
    return true;
  }

  /** Nothing may be stored any more: the page has gone, or the changes were given up. */
  close = () => {
    clearTimeout(this.timer);
    this.stored = this.edits;
  };
}
