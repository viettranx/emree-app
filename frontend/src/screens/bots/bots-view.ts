import { Bot, type Template } from '../../api/localai/internal/bots';
import { fromTemplate, NEW_ACCESS } from './character';

export type BotsTab = 'bots' | 'templates';

/** Where the person is within the assistants. */
export type BotsView =
  | { name: 'list'; tab: BotsTab }
  | { name: 'create'; template: string }
  /** `start` without an id is a new one that is not stored yet. */
  | { name: 'edit'; start: Bot; fromChat?: boolean }
  | { name: 'template'; start: Template };

export const BOTS_LIST: BotsView = { name: 'list', tab: 'bots' };
export const TEMPLATES_LIST: BotsView = { name: 'list', tab: 'templates' };

export const newBot = (template: Template | undefined, soul: string): BotsView => ({ name: 'edit', start: new Bot({ ...fromTemplate(template), ...NEW_ACCESS, soul }) });
