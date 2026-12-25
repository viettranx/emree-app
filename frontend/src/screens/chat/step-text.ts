import { StepState, type Step } from '../../api/localai/internal/agent';
import { formatMoment } from '../../lib/format';
import { t, type TextKey } from '../../lib/translate';
import { isBarred, webAbout, webAsked, whyWebFailed } from './web-step-text';

const TOOLS = ['list_folder', 'search_files', 'read_file', 'edit_file', 'create_file', 'web_search', 'web_read', 'get_time'] as const;
type Tool = (typeof TOOLS)[number];
/** A tool this page does not know is told in general words. */
const known = (tool: string): Tool | 'other' => TOOLS.find((one) => one === tool) ?? 'other';

const WHY: Record<string, TextKey> = {
  not_found: 'step.why_not_found',
  no_folder: 'step.why_no_folder',
  read_only: 'step.why_read_only',
  format: 'step.why_format',
  too_big: 'step.why_too_big',
  exists: 'step.why_exists',
  stale: 'step.why_stale',
  bad_request: 'step.why_bad_request',
  repeated: 'step.why_repeated',
  unavailable: 'step.why_unavailable',
  timeout: 'step.why_timeout',
  write_failed: 'step.why_write_failed',
};
export const whyFailed = (step: Step) => t((onWeb(step.tool) && whyWebFailed(step)) || WHY[step.code] || 'step.why_other');

export const onWeb = (tool: string) => tool === 'web_search' || tool === 'web_read';
export const isChange = (tool: string) => tool === 'edit_file' || tool === 'create_file';
/** The file on the disk is another one than before. */
export const hasChanged = ({ tool, state }: Step) => isChange(tool) && state === StepState.Done;
export const isActive = ({ state }: Step) => state === StepState.Waiting || state === StepState.Running;

/**
 * Names and contents come from files and models. Letters that turn the direction of writing could make a name
 * look like another one ("exe.docx"), so they are shown as what they are: something odd.
 */
export const plain = (text: string) => text.replace(/[\u200e\u200f\u202a-\u202e\u2066-\u2069]/g, '\ufffd');

/** "Hợp đồng/2026/a.docx" is "a.docx" in "Hợp đồng › 2026". */
export function splitPath(path: string): { name: string; place: string } {
  const parts = plain(path).split('/').filter(Boolean);
  const name = parts.pop() ?? '';
  return { name, place: parts.join(' › ') };
}

/** Inside a sentence: "đọc tệp", "read the file". */
const act = (tool: string) => t(`step.act_${known(tool)}`);

export function stepTitle(step: Step): string {
  const { tool, state } = step;
  if (isBarred(step)) return t('web.barred');
  switch (state) {
    case StepState.Done:
      return t(`step.did_${known(tool)}`);
    case StepState.Failed:
      return t(`step.failed_${known(tool)}`);
    case StepState.Waiting:
      return t('step.waiting', { act: act(tool) });
    case StepState.Denied:
      return t('step.denied', { act: act(tool) });
    case StepState.Stopped:
      return t('step.stopped', { act: act(tool) });
    default:
      return t(`step.doing_${known(tool)}`);
  }
}

/** What the step is about, next to its title. The card below a waiting one tells it better. */
export function stepAbout(step: Step): string {
  const { tool, state, path, query, total, detail } = step;
  if (state === StepState.Waiting) return '';
  if (onWeb(tool)) return webAbout(step);
  const done = state === StepState.Done;
  if (tool === 'get_time') return done ? formatMoment(detail) : '';
  if (tool === 'search_files') return t(done ? 'step.count_search_files' : 'step.query', { name: plain(query), n: String(total) });
  const { name } = splitPath(path);
  if (tool !== 'list_folder') return name;
  const folder = name || t('step.all_folders');
  return done ? t('step.count_list_folder', { name: folder, n: String(total) }) : folder;
}

const ASK: Partial<Record<string, TextKey>> = { create_file: 'step.ask_create_file', web_search: 'web.ask_search', web_read: 'web.ask_read' };
export const askTitle = ({ tool }: Step) => t(ASK[tool] ?? 'step.ask_edit_file');
export const askSpoken = (step: Step) => t('step.ask_say', { act: act(step.tool), name: onWeb(step.tool) ? webAsked(step) : splitPath(step.path).name });

const CALLING: Partial<Record<string, TextKey>> = { create_file: 'step.calling_create_file', edit_file: 'step.calling_edit_file', web_search: 'web.calling_search', web_read: 'web.calling_read' };
export const callingText = (tool: string) => t(CALLING[tool] ?? 'step.calling_other');
