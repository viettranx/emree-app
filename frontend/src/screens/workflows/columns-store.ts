import * as ReportsService from '../../api/localai/internal/api/reportsservice';
import * as WorkflowService from '../../api/localai/internal/api/workflowservice';
import type { FileRef } from '../../api/localai/internal/flow';
import { CallError, messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { Opened, TableNeed } from '../reports/report-api';

type Roles = Record<string, string>;
export type FileColumns = {
  /** The chosen files this is about. */
  files: Record<string, FileRef>;
  /** Null while it is read, and when it could not be read. */
  opened: Opened | null;
  /** Why it could not be read. */
  failed: string;
  /** What is chosen where the app asks, by table. */
  answers: Record<string, Roles>;
  remember: boolean;
};

const idsOf = (files: Record<string, FileRef>) => Object.entries(files).map(([node, { id }]) => `${node} ${id}`).join();

/** What the person chooses for a table: the likelier column until they take another one. */
export const answersOf = ({ answers }: FileColumns, { id, ask }: TableNeed): Roles =>
  Object.fromEntries(ask.map(({ role, choices }) => [role, answers[id]?.[role] ?? choices.find(({ best }) => best)?.column ?? '']));

/** What the columns of the files in a form mean, by workflow and the node that makes a report of them. It stays while the person looks at other pages. */
export class ColumnsStore extends Store<Record<string, FileColumns | undefined>> {
  constructor() {
    super({});
  }

  /** Looks at the files, once for the same ones. */
  read = async (key: string, files: Record<string, FileRef>) => {
    const before = this.state[key];
    if (before && idsOf(before.files) === idsOf(files)) return;
    if (before?.opened) this.close(before.opened);
    if (Object.keys(files).length === 0) return this.set({ [key]: undefined });
    const mine: FileColumns = { files, opened: null, failed: '', answers: {}, remember: before?.remember ?? true };
    this.set({ [key]: mine });
    let next: FileColumns | undefined;
    try {
      const opened = await this.open(key, files);
      next = opened ? { ...mine, opened } : undefined; // no table to ask about
    } catch (error) {
      next = { ...mine, failed: messageOf(error) };
    }
    if (this.state[key]?.files === files) this.set({ [key]: next });
    else if (next?.opened) this.close(next.opened);
  };

  answer = (key: string, table: string, role: string, column: string) =>
    this.change(key, ({ answers }) => ({ answers: { ...answers, [table]: { ...answers[table], [role]: column } } }));
  remember = (key: string, remember: boolean) => this.change(key, () => ({ remember }));

  assign = async (key: string, table: string, columns: Roles) => {
    const now = this.state[key];
    if (!now?.opened) return;
    let opened: Opened | null;
    try {
      opened = await this.say(now.opened, table, columns, now.remember);
    } catch (error) {
      if (!(error instanceof CallError) || error.code !== 'report_closed') throw error;
      opened = await this.open(key, now.files); // Go keeps only a few tables open: open it again as it was
      for (const { id, said } of now.opened.tables) if (opened && Object.keys(said).length > 0) opened = await this.say(opened, id, said as Roles, false);
      if (opened) opened = await this.say(opened, table, columns, now.remember);
    }
    if (this.state[key]?.files === now.files) this.change(key, () => ({ opened }));
  };

  /** Settles what the app asked, and gives what a run has to know: by table, role to column. */
  settle = async (key: string): Promise<Record<string, Roles>> => {
    for (const { id, ask } of this.state[key]?.opened?.tables ?? []) {
      const now = this.state[key];
      const table = now?.opened?.tables.find((one) => one.id === id);
      if (ask.length > 0 && now && table) await this.assign(key, id, answersOf(now, table));
    }
    return Object.fromEntries((this.state[key]?.opened?.tables ?? []).filter(({ said }) => Object.keys(said).length > 0).map(({ id, said }) => [id, said as Roles]));
  };

  private change(key: string, how: (now: FileColumns) => Partial<FileColumns>) {
    const now = this.state[key];
    if (now) this.set({ [key]: { ...now, ...how(now) } });
  }
  private open = (key: string, files: Record<string, FileRef>) => {
    const [workflow = '', node = ''] = key.split(' ');
    return unwrap(WorkflowService.Columns(workflow, node, files), null);
  };
  private say = ({ session }: Opened, table: string, columns: Roles, remember: boolean) => unwrap(ReportsService.Assign(session, table, columns, remember), null);
  private close = ({ session }: Opened) => void unwrap(ReportsService.Close(session), false).catch(() => {}); // Go forgets it by itself later
}
