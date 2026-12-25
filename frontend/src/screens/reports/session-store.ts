import * as ReportsService from '../../api/localai/internal/api/reportsservice';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { ReportRemark } from '../../lib/use-app-event';
import { must } from '../workflows/workflows-store';
import type { Opened, Page, Query } from './report-api';
import { tellWhy } from './report-text';

/** What the person looks at. An empty period or comparison is the one the template begins with. */
export type Filter = Pick<Query, 'period' | 'from' | 'to' | 'compare' | 'where' | 'detail'> & {
  /** One value that was pressed in the page. It stands before what was chosen for that column. */
  only: { role: string; value: string } | null;
};
/** hidden: a button writes it. ready: it stands in the page. */
export type Remark = 'hidden' | 'writing' | 'ready' | 'failed';
export type SessionState = {
  opened: Opened | null;
  filter: Filter;
  page: Page | null;
  loading: boolean;
  /** Why the page could not be made. */
  failed: string | null;
  remark: Remark;
  /** Something was changed since the remark was written. */
  outdated: boolean;
  /** Why the remark could not be written, in words. */
  why: string;
};

const START: Filter = { period: '', from: '', to: '', compare: '', where: {}, detail: true, only: null };
const CLOSED: SessionState = { opened: null, filter: START, page: null, loading: false, failed: null, remark: 'hidden', outdated: false, why: '' };

/** One open file: which column means what, and the report made from it. */
export class SessionStore extends Store<SessionState> {
  private newest = 0;
  dark = false;
  /** The first remark comes by itself. When that one fails nobody asked for it, so nobody is told. */
  private unasked = false;

  constructor() {
    super(CLOSED);
  }

  get id() {
    return this.state.opened?.session ?? '';
  }

  open = (opened: Opened) => {
    if (opened.session !== this.id) this.close();
    this.set({ ...CLOSED, opened });
  };
  close = () => {
    const { id } = this;
    this.newest++;
    this.set(CLOSED);
    if (id) void unwrap(ReportsService.Close(id), false).catch(() => {}); // Go forgets it by itself later
  };

  /** `table`: a second one, or empty for the table of the report itself. */
  assign = (columns: Record<string, string>, remember: boolean, table = '') => this.takeOver(ReportsService.Assign(this.id, table, columns, remember));
  pickMore = (table: string) => this.takeOver(ReportsService.PickMore(this.id, table));
  takeMore = (table: string, dropped: string) => this.takeOver(ReportsService.TakeMore(this.id, table, dropped));
  dropMore = (table: string) => this.takeOver(ReportsService.DropMore(this.id, table));
  /** The same file with other columns or tables. A null answer: the person cancelled. */
  private async takeOver(answer: ReturnType<typeof ReportsService.PickMore>) {
    const opened = await unwrap(answer, null);
    if (opened?.session === this.id) this.set({ opened });
  }

  query = (draft = ''): Query => {
    const { only, where, ...rest } = this.state.filter;
    return { ...rest, where: only ? { ...where, [only.role]: [only.value] } : where, dark: this.dark, draft };
  };

  /** Makes the page. The old one stays until the new one is in, and only the newest answer counts. */
  show = async (dark = this.dark) => {
    if (!this.id) return;
    const mine = ++this.newest;
    const first = this.state.page === null;
    this.dark = dark;
    this.set({ loading: true, failed: null });
    try {
      const page = must(await unwrap(ReportsService.View(this.id, this.query()), null));
      if (mine !== this.newest) return;
      const remark = page.remark === 'ready' ? 'ready' : this.state.remark === 'ready' ? 'hidden' : this.state.remark;
      this.set({ page, loading: false, remark, outdated: remark === 'ready' ? false : this.state.outdated });
      if (first && remark === 'hidden' && !page.empty && !this.state.opened?.sample) void this.write(true);
    } catch (error) {
      if (mine === this.newest) this.set({ loading: false, failed: messageOf(error) });
    }
  };

  /** Shows something else. What was written about the old numbers goes, also when it is being written. */
  change = (change: Partial<Filter>) => {
    if (this.state.remark === 'writing') this.stop();
    this.set({ filter: { ...this.state.filter, ...change }, remark: 'hidden', why: '', outdated: true });
    void this.show();
  };

  write = async (unasked = false) => {
    this.unasked = unasked;
    this.set({ remark: 'writing', why: '' });
    try {
      await unwrap(ReportsService.WriteRemark(this.id, this.query()), false);
    } catch (error) {
      this.fail(messageOf(error));
    }
  };
  stop = () => {
    this.set({ remark: 'hidden' });
    void unwrap(ReportsService.StopRemark(this.id), false).catch(() => {});
  };
  private fail(why: string) {
    if (this.state.remark === 'writing') this.set(this.unasked ? { remark: 'hidden' } : { remark: 'failed', why });
  }

  save = () => unwrap(ReportsService.Save(this.id, this.query()), '');
  print = () => unwrap(ReportsService.Print(this.id, this.query()), '');

  onRemark = ({ session, state, code }: ReportRemark) => {
    if (session !== this.id || this.state.remark !== 'writing') return; // it was stopped or is about something else
    if (state === 'done') void this.show().then(() => this.state.remark === 'writing' && this.set({ remark: 'hidden' })); // never left waiting for a page without it
    if (state === 'failed') this.fail(tellWhy(code));
  };
}
