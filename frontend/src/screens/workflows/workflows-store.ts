import { WorkflowService, type PictureNeed } from '../../api/localai/internal/api';
import type { Info, Question, Reply, RunInfo, RunView, StartOptions } from '../../api/localai/internal/flow';
import { CallError, messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import { t } from '../../lib/translate';
import type { WorkflowNodeMoved, WorkflowRunMoved } from '../../lib/use-app-event';
import type { CallState } from '../../lib/use-call';
import { ColumnsStore } from './columns-store';
import type { FormValues } from './form-values';
import { byKind, readGraph, type Graph, type Manifests } from './graph';
import { isActive, nodeMoved, runMoved } from './run-states';

export type WorkflowsState = {
  list: CallState<Info[]>;
  nodes: CallState<Manifests>;
  /** The runs of each workflow, the newest first. */
  runs: Record<string, RunInfo[]>;
  /** The runs that were looked at, with all their nodes. */
  views: Record<string, RunView>;
  /** How far a node that works right now is, by run and node. */
  fractions: Record<string, Record<string, number>>;
  /** What all runs want to know. */
  questions: Question[];
  /** What was filled in and not started yet, by workflow. */
  forms: Record<string, FormValues>;
  /** What this computer has for pictures and clips; null until it is known. */
  pictures: PictureNeed[] | null;
};

/** For an answer that is only empty when something is wrong. */
export function must<T>(data: T | null): T {
  if (data === null) throw new CallError('unexpected', t('error.unexpected'));
  return data;
}

export class WorkflowsStore extends Store<WorkflowsState> {
  readonly columns = new ColumnsStore();
  private newest = 0;
  private asked = 0;
  /** Runs that moved while they were being loaded, so the answer may be old. */
  private loading = new Map<string, boolean>();

  constructor() {
    super({ list: { status: 'loading' }, nodes: { status: 'loading' }, runs: {}, views: {}, fractions: {}, questions: [], forms: {}, pictures: null });
  }

  load = async () => {
    const mine = ++this.newest;
    let list: WorkflowsState['list'];
    try {
      list = { status: 'ready', data: await unwrap(WorkflowService.List(), []) };
    } catch (error) {
      list = { status: 'failed', message: messageOf(error) };
    }
    if (mine !== this.newest) return;
    this.set({ list });
    if (list.status === 'ready') await Promise.all(list.data.map(({ id }) => this.loadRuns(id)));
  };

  loadNodes = async () => {
    if (this.state.nodes.status === 'ready') return; // they are part of the app and never change
    try {
      this.set({ nodes: { status: 'ready', data: byKind(await unwrap(WorkflowService.ListNodes(), [])) } });
    } catch (error) {
      this.set({ nodes: { status: 'failed', message: messageOf(error) } });
    }
  };

  /** Quiet when it fails: a run says itself what is missing. */
  loadPictures = async () => {
    try {
      this.set({ pictures: await unwrap(WorkflowService.PictureNeeds(), []) });
    } catch {
      // The next event asks again.
    }
  };

  /** Quiet when it fails: the list of runs is only an extra on every page that shows it. */
  loadRuns = async (workflow: string) => {
    try {
      const runs = await unwrap(WorkflowService.Runs(workflow), []);
      this.set({ runs: { ...this.state.runs, [workflow]: runs } });
    } catch {
      // The next event or the next visit asks again.
    }
  };

  loadQuestions = async () => {
    const mine = ++this.asked;
    try {
      const questions = await unwrap(WorkflowService.Questions(''), []);
      if (mine === this.asked) this.set({ questions });
    } catch {
      // As above.
    }
  };

  /** Loads a run with its nodes, and once more when it moved meanwhile. */
  loadView = async (run: string) => {
    if (this.loading.has(run)) return void this.loading.set(run, true);
    try {
      do {
        this.loading.set(run, false);
        const view = await unwrap<RunView | null>(WorkflowService.View(run), null);
        if (view) this.set({ views: { ...this.state.views, [run]: { ...view, nodes: view.nodes ?? [], errors: view.errors ?? [] } } });
      } while (this.loading.get(run));
    } finally {
      this.loading.delete(run);
    }
  };

  onRun = (event: WorkflowRunMoved) => {
    const { run, workflow, state } = event;
    if (this.loading.has(run)) this.loading.set(run, true);
    const runs = this.state.runs[workflow];
    const before = runs?.find((one) => one.id === run) ?? this.state.views[run];
    const view = this.state.views[run];
    this.set({
      ...(runs && { runs: { ...this.state.runs, [workflow]: runs.map((one) => (one.id === run ? runMoved(one, event) : one)) } }),
      ...(view && { views: { ...this.state.views, [run]: runMoved(view, event) } }),
    });
    if (before?.state === state) return;
    // Another state has more to tell than the event says: when it ended, what failed, what is asked.
    if (!isActive(state)) this.set({ fractions: { ...this.state.fractions, [run]: {} } });
    void this.loadRuns(workflow);
    void this.loadQuestions();
    if (view) void this.loadView(run).catch(() => {});
  };

  onNode = (event: WorkflowNodeMoved) => {
    const { run, node, fraction } = event;
    if (this.loading.has(run)) this.loading.set(run, true);
    const view = this.state.views[run];
    const failedMore = event.failed > (view?.nodes.find((one) => one.node === node)?.failed ?? 0);
    this.set({
      fractions: { ...this.state.fractions, [run]: { ...this.state.fractions[run], [node]: fraction } },
      ...(view && { views: { ...this.state.views, [run]: nodeMoved(view, event) } }),
    });
    if (view && failedMore) void this.loadView(run).catch(() => {}); // why it failed stands only there
  };

  onAsking = () => void this.loadQuestions();

  fill = (workflow: string, node: string, value: unknown) => this.set({ forms: { ...this.state.forms, [workflow]: { ...this.state.forms[workflow], [node]: value } } });

  start = async (workflow: string, options: StartOptions) => {
    const { run, problems } = await unwrap(WorkflowService.Start(workflow, options), { run: '', problems: [] });
    if (run) await Promise.all([this.loadRuns(workflow), this.loadView(run)]);
    return { run, problems: problems ?? [] };
  };
  cancel = async (run: string) => void (await unwrap(WorkflowService.Cancel(run), false));
  resume = async (run: string) => void (await unwrap(WorkflowService.Resume(run), false));
  answer = async ({ run, node, item }: Question, reply: Reply) => {
    await unwrap(WorkflowService.Answer(run, node, item, reply), false);
    this.asked++; // an answer that is on its way still has this question
    this.set({ questions: this.state.questions.filter((one) => one.run !== run || one.node !== node || one.item !== item) });
    void this.loadQuestions();
  };
  removeRun = async (workflow: string, run: string) => {
    await unwrap(WorkflowService.DeleteRun(run), false);
    const { [run]: _, ...views } = this.state.views;
    this.set({ views, runs: { ...this.state.runs, [workflow]: (this.state.runs[workflow] ?? []).filter(({ id }) => id !== run) } });
  };

  /** Not "rename" in Go: a new version with another name. */
  rename = async (id: string, name: string) => {
    const { graph } = must(await unwrap(WorkflowService.Get(id, 0), null));
    await unwrap(WorkflowService.Save({ ...graph, name }), null);
    await this.load();
  };
  copy = async (id: string, name: string) => this.added(await unwrap(WorkflowService.Copy(id, name), null));
  /** Stores a graph that has lost its place as a new workflow. */
  saveAs = async (graph: Graph, name: string) => {
    const { graph: made } = must(await unwrap(WorkflowService.Create(name), null));
    const { id, rev } = readGraph(made);
    return this.added(await unwrap(WorkflowService.Save({ ...graph, id, rev, name }), null));
  };
  create = async (name: string) => this.added(await unwrap(WorkflowService.Create(name), null));
  /** Null when the person chose no file. */
  import = async () => {
    const view = await unwrap(WorkflowService.Import(), null);
    if (view) await this.load();
    return view;
  };
  /** Puts the original in its place, as a new version. */
  restore = async (id: string) => {
    await unwrap(WorkflowService.Restore(id), null);
    const { [id]: _, ...forms } = this.state.forms; // the fields may be others now
    this.set({ forms });
    await this.load();
  };
  remove = async (id: string) => {
    await unwrap(WorkflowService.Delete(id), false);
    const { [id]: _, ...forms } = this.state.forms;
    this.set({ forms });
    await this.load();
  };

  private added = async (view: { graph: { id: string } | null } | null): Promise<string> => {
    const { id } = must(must(view).graph);
    await this.load();
    return id;
  };
}
