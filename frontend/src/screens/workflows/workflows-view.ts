import type { Said } from './editor/assist/assist-store';

/** Where the person is within the workflows. */
export type WorkflowsView =
  | { name: 'list' }
  /** `run`: the run whose results are on the page, null for a new one. */
  | { name: 'use'; id: string; run?: string | null }
  | { name: 'edit'; id: string; /** The assistant is open, with what was said in another editor. */ talk?: Said[] };

export const WORKFLOWS_LIST: WorkflowsView = { name: 'list' };
/** The built-in workflow behind "Họp xong có ngay biên bản": internal/flow/nodes/ready. */
export const MEETING_WORKFLOW = 'meeting-minutes';
/** The one that reads photos and scans of papers into a table. */
export const PAPERS_WORKFLOW = 'documents-to-table';
