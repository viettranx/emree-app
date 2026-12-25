import { ArrowDownWideNarrow, AudioLines, BetweenVerticalStart, Calculator, Captions, ChartColumn, Clapperboard, Columns3, Combine, Eraser, FileAudio, FileChartColumn, FilePen, FileSpreadsheet, FileText, FileUp, Files, Filter, Grid3x3, Hand, HandCoins, Hash, Image, ImagePlus, Images, Languages, LayoutTemplate, List, ListChecks, ListOrdered, ListPlus, Merge, MessageSquare, Monitor, MousePointerClick, Pin, Rows3, Sheet, Shirt, Sigma, SpellCheck, Split, Table, TextCursorInput, ToggleRight, WandSparkles, Wallet, Workflow, type LucideIcon } from 'lucide-react';
import { t, type TextKey } from '../../lib/translate';

/** The icons Go names in its nodes and workflows. A name that is not here gets the common one. */
const ICONS: Record<string, LucideIcon> = {
  'arrow-down-wide-narrow': ArrowDownWideNarrow, 'audio-lines': AudioLines, 'between-vertical-start': BetweenVerticalStart, calculator: Calculator, captions: Captions, 'chart-column': ChartColumn,
  'columns-3': Columns3, combine: Combine, eraser: Eraser, 'file-audio': FileAudio, 'file-pen': FilePen, 'file-spreadsheet': FileSpreadsheet, 'file-text': FileText, 'file-up': FileUp, files: Files, filter: Filter,
  'grid-3x3': Grid3x3, hand: Hand, hash: Hash, languages: Languages, 'layout-template': LayoutTemplate, list: List, 'list-checks': ListChecks, 'list-ordered': ListOrdered, 'list-plus': ListPlus, merge: Merge,
  'message-square': MessageSquare, monitor: Monitor, 'mouse-pointer-click': MousePointerClick, pin: Pin, 'rows-3': Rows3, sheet: Sheet, sigma: Sigma, 'spell-check': SpellCheck, split: Split, table: Table,
  'text-cursor-input': TextCursorInput, 'toggle-right': ToggleRight, 'file-chart-column': FileChartColumn, 'hand-coins': HandCoins, wallet: Wallet,
  image: Image, images: Images, 'image-plus': ImagePlus, 'wand-sparkles': WandSparkles, shirt: Shirt, clapperboard: Clapperboard,
};
export const iconOf = (name: string | undefined): LucideIcon => ICONS[name ?? ''] ?? Workflow;

/** What a node is for. In this order they stand in the list of nodes. */
export const GROUPS: { id: string; title: TextKey; tile: string; fill: string }[] = [
  { id: 'io', title: 'flow.group_io', tile: 'bg-idle/15 text-text-secondary', fill: 'var(--color-idle)' },
  { id: 'doc', title: 'flow.group_doc', tile: 'bg-cat-doc/12 text-cat-doc', fill: 'var(--color-cat-doc)' },
  { id: 'ai', title: 'flow.group_ai', tile: 'bg-accent/12 text-accent', fill: 'var(--color-accent)' },
  { id: 'table', title: 'flow.group_table', tile: 'bg-success/12 text-success', fill: 'var(--color-success)' },
  { id: 'audio', title: 'flow.group_audio', tile: 'bg-cat-audio/12 text-cat-audio', fill: 'var(--color-cat-audio)' },
  { id: 'img', title: 'flow.group_img', tile: 'bg-cat-image/12 text-cat-image', fill: 'var(--color-cat-image)' },
  { id: 'vid', title: 'flow.group_vid', tile: 'bg-cat-fashion/12 text-cat-fashion', fill: 'var(--color-cat-fashion)' },
  { id: 'flow', title: 'flow.group_flow', tile: 'bg-warning/15 text-warning', fill: 'var(--color-warning)' },
];
const COMMON = { id: '', title: 'flow.group_other', tile: 'bg-surface-tertiary text-text-secondary', fill: 'var(--color-idle)' } as const;
export const groupOf = (id: string | undefined) => GROUPS.find((group) => group.id === id) ?? COMMON;

/** What goes through a wire. The colour is a CSS value, because wires and ports are drawn with it. */
const KINDS: Record<string, { title: TextKey; colour: string }> = {
  text: { title: 'flow.kind_text', colour: 'var(--color-info)' },
  transcript: { title: 'flow.kind_transcript', colour: 'var(--color-cat-audio)' },
  audio: { title: 'flow.kind_audio', colour: 'var(--color-cat-audio)' },
  image: { title: 'flow.kind_image', colour: 'var(--color-cat-image)' },
  video: { title: 'flow.kind_video', colour: 'var(--color-cat-fashion)' },
  table: { title: 'flow.kind_table', colour: 'var(--color-success)' },
  json: { title: 'flow.kind_json', colour: 'var(--color-warning)' },
  bool: { title: 'flow.kind_bool', colour: 'var(--color-idle)' },
  number: { title: 'flow.kind_number', colour: 'var(--color-idle)' },
  file: { title: 'flow.kind_file', colour: 'var(--color-cat-doc)' },
};
export const colourOf = (kind: string) => KINDS[kind]?.colour ?? 'var(--color-text-muted)';
export const tellKind = (kind: string) => t(KINDS[kind]?.title ?? 'flow.kind_any');
/** "Chữ hoặc Bản chép lời", for a port that takes more than one kind. */
export const tellKinds = (kinds: string[]) => (kinds.includes('any') ? t('flow.kind_any') : kinds.map(tellKind).join(t('flow.kind_or')));
