import * as ReportsService from '../../api/localai/internal/api/reportsservice';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { ReportAssistant } from '../../lib/use-app-event';
import type { CallState } from '../../lib/use-call';
import { must } from '../workflows/workflows-store';
import { DraftStore } from './editor/draft-store';
import type { Card, Library, Opened } from './report-api';
import { SessionStore } from './session-store';

/** Where the person is within the reports. */
export type ReportsView = { name: 'library' } | { name: 'file'; template: Card } | { name: 'report' } | { name: 'edit'; editing: DraftStore };
export const REPORTS_LIBRARY: ReportsView = { name: 'library' };
export type LibraryTab = 'ready' | 'mine';
export type ReportsState = { view: ReportsView; tab: LibraryTab; library: CallState<Library> };

const NOTHING: Library = { areas: [], mine: [] };

/** The templates, and what is open. It lives above the pages, so a report is still there after a look at another page. */
export class ReportsStore extends Store<ReportsState> {
  readonly session = new SessionStore();
  private newest = 0;

  constructor() {
    super({ view: REPORTS_LIBRARY, tab: 'ready', library: { status: 'loading' } });
  }

  load = async () => {
    const mine = ++this.newest;
    let library: ReportsState['library'];
    try {
      library = { status: 'ready', data: { ...NOTHING, ...(await unwrap(ReportsService.Templates(), NOTHING)) } };
    } catch (error) {
      library = { status: 'failed', message: messageOf(error) };
    }
    if (mine === this.newest) this.set({ library });
  };

  showTab = (tab: LibraryTab) => this.set({ tab });
  /** The open file is no longer needed there. */
  toLibrary = () => {
    this.dropDraft();
    this.session.close();
    this.set({ view: REPORTS_LIBRARY });
  };
  /** Back to the columns of the open file. */
  toFile = (template: Card) => this.set({ view: { name: 'file', template } });
  toReport = () => {
    this.dropDraft();
    this.set({ view: { name: 'report' } });
  };

  /** Begins with a template: the file comes next. */
  use = (template: Card) => {
    this.session.close();
    this.toFile(template);
  };
  pick = async (template: Card) => this.opened(await unwrap(ReportsService.Pick(template.id), null));
  /** A file that was dropped on the window. Go gave it this name. */
  take = async (template: Card, dropped: string) => this.opened(await unwrap(ReportsService.Take(template.id, dropped), null));
  /** The open file goes on with another template. */
  switchTo = async (template: Card) => this.opened(await unwrap(ReportsService.Switch(this.session.id, template.id), null));
  /** A null answer: the person cancelled. */
  private opened(opened: Opened | null) {
    if (!opened) return;
    this.session.open(opened);
    this.toFile(opened.template);
  }
  openSample = async (id: string) => {
    this.session.open(must(await unwrap(ReportsService.Sample(id), null)));
    this.toReport();
  };

  /** Changes a template on the open report, or on invented numbers when none is open. Go makes a copy of a built-in one. */
  edit = async (id: string) => {
    if (!this.session.id) this.session.open(must(await unwrap(ReportsService.Sample(id), null)));
    const draft = must(await unwrap(ReportsService.Draft(id, this.session.id), null));
    this.set({ view: { name: 'edit', editing: new DraftStore(draft, this.session) } });
  };
  /** Stores the changes and goes on with the template that has them. */
  keepDraft = async (editing: DraftStore) => {
    const { id } = await editing.keep();
    await this.edit(id);
    void this.load();
  };
  /** Another page of the app was opened. A draft without changes may wait; one that was stored or given up is over. */
  leaveDraft = (editing: DraftStore) => {
    const { view } = this.state;
    if (view.name === 'edit' && view.editing === editing && (editing.kept || editing.state.draft.changed)) this.toReport();
  };
  private dropDraft() {
    const { view } = this.state;
    if (view.name === 'edit' && !view.editing.kept) view.editing.drop();
  }
  onAssistant = (event: ReportAssistant) => {
    const { view } = this.state;
    if (view.name === 'edit') view.editing.onAssistant(event);
  };

  /** Shows the person's own templates with the new one among them. */
  copy = async (id: string) => {
    await unwrap(ReportsService.Copy(id), null);
    await this.load();
    this.showTab('mine');
  };
  rename = (id: string, name: string) => this.change(ReportsService.Rename(id, name));
  restore = (id: string) => this.change(ReportsService.Restore(id));
  remove = (id: string) => this.change(ReportsService.Delete(id));
  export = (id: string) => unwrap(ReportsService.Export(id), '');
  import = async (): Promise<Card | null> => {
    const card = await unwrap(ReportsService.Import(), null);
    if (!card?.id) return null;
    await this.load();
    this.showTab('mine');
    return card;
  };

  private async change(answer: ReturnType<typeof ReportsService.Rename> | ReturnType<typeof ReportsService.Delete>) {
    try {
      await unwrap<Card | boolean | null>(answer as ReturnType<typeof ReportsService.Rename>, null);
    } finally {
      await this.load();
    }
  }
}
