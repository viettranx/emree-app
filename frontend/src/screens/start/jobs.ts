import { AudioLines, Bot, ChartColumn, Clapperboard, FileText, ImagePlus, Languages, LibraryBig, MessageSquare, NotebookPen, ScanText, Shirt, SpellCheck, Volume2, WandSparkles, type LucideIcon } from 'lucide-react';
import type { TextKey } from '../../lib/translate';
import type { Role } from '../models/model-actions';

/** Who does a step: the person's own model for a kind of work, a model that is planned, the app without any model, or macOS. */
export type Doer = Role | 'app' | 'macos' | { family: string; name: string };
export const isRole = (by: Doer): by is Role => typeof by === 'string' && by !== 'app' && by !== 'macos';
export type Step = { label: TextKey; by: Doer };
export type Opens = 'chat' | 'text' | 'document' | 'bots' | 'transcribe' | 'meeting' | 'knowledge' | 'reports' | 'proofread' | 'papers' | 'try-on' | 'make-image' | 'edit-image' | 'voice';

/** opens is missing while this version cannot do the job yet. */
export type Job = { id: string; icon: LucideIcon; title: TextKey; text: TextKey; gives: TextKey[]; steps: Step[]; opens?: Opens; bigCard?: boolean; /** This system does it with other steps. */ on?: { os: string; steps: Step[] } };
export type JobGroup = { id: string; title: TextKey; icon: LucideIcon; look: Look; jobs: Job[] };

/** Colour says which family a job belongs to, never its state. */
export const LOOKS = {
  doc: { text: 'text-cat-doc', tile: 'bg-cat-doc/12 text-cat-doc', hover: 'group-hover:bg-cat-doc group-hover:text-surface-primary' },
  audio: { text: 'text-cat-audio', tile: 'bg-cat-audio/12 text-cat-audio', hover: 'group-hover:bg-cat-audio group-hover:text-surface-primary' },
  image: { text: 'text-cat-image', tile: 'bg-cat-image/12 text-cat-image', hover: 'group-hover:bg-cat-image group-hover:text-surface-primary' },
  fashion: { text: 'text-cat-fashion', tile: 'bg-cat-fashion/12 text-cat-fashion', hover: 'group-hover:bg-cat-fashion group-hover:text-surface-primary' },
};
export type Look = keyof typeof LOOKS;

/** What the built-in workflow for minutes does, in internal/flow/nodes/ready. */
const MEETING: Step[] = [{ label: 'step.sound', by: 'app' }, { label: 'step.listen', by: 'speech' }, { label: 'step.proofread', by: 'chat' }, { label: 'step.minutes', by: 'chat' }, { label: 'step.minutes_file', by: 'app' }];
const ARRANGE: Step = { label: 'step.arrange', by: 'chat' };
const H3 = { family: 'minimax', name: 'MiniMax H3' };

/** What this system does with a job. */
export const jobOn = (os: string, job: Job): Job => (job.on?.os === os ? { ...job, steps: job.on.steps } : job);

/** The app makes pictures only on NVIDIA cards, so “soon” would promise too much on a Mac. The ids are those of the start page and of the first steps. */
export const needsNvidia = (os: string, id: string) => os === 'darwin' && ['make-image', 'edit-image', 'try-on', 'outfit-video', 'media', 'fashion'].includes(id);

/** Everything the app is meant to do, by the kind of work, with the models that do it one after the other. */
export const JOB_GROUPS: JobGroup[] = [
  {
    id: 'write', title: 'start.group_write', icon: MessageSquare, look: 'doc',
    jobs: [
      { id: 'chat', icon: MessageSquare, title: 'job.chat', text: 'job.chat_text', gives: ['job.gives_answer', 'job.gives_draft'], steps: [{ label: 'step.answer', by: 'chat' }], opens: 'chat' },
      { id: 'text', icon: Languages, title: 'job.text', text: 'job.text_text', gives: ['job.gives_translation'], steps: [{ label: 'step.translate', by: 'translate' }], opens: 'text' },
      { id: 'document', icon: FileText, title: 'job.document', text: 'job.document_text', gives: ['document.kind_translated', 'document.kind_bilingual'], steps: [{ label: 'step.translate', by: 'translate' }], opens: 'document' },
    ],
  },
  {
    id: 'audio', title: 'start.group_audio', icon: AudioLines, look: 'audio',
    jobs: [
      { id: 'meeting', icon: NotebookPen, title: 'job.meeting', text: 'job.meeting_text', gives: ['job.gives_minutes', 'job.gives_tasks', 'job.gives_transcript'], steps: MEETING, opens: 'meeting' },
      { id: 'transcribe', icon: AudioLines, title: 'job.transcribe', text: 'job.transcribe_text', gives: ['job.gives_transcript', 'job.gives_subtitles'], steps: [{ label: 'step.sound', by: 'app' }, { label: 'step.listen', by: 'speech' }], opens: 'transcribe' },
      { id: 'voice', icon: Volume2, title: 'job.voice', text: 'job.voice_text', gives: ['job.gives_sound'], opens: 'voice', steps: [{ label: 'step.read_aloud', by: { family: 'vieneu', name: 'VieNeu-TTS v3 Turbo' } }] },
    ],
  },
  {
    id: 'papers', title: 'start.group_papers', icon: FileText, look: 'doc',
    jobs: [
      { id: 'scan', icon: ScanText, title: 'job.scan', text: 'job.scan_text', gives: ['job.gives_table'], steps: [{ label: 'step.read', by: 'ocr' }, ARRANGE], opens: 'papers', on: { os: 'darwin', steps: [{ label: 'step.read', by: 'macos' }, ARRANGE] } },
      { id: 'report', icon: ChartColumn, title: 'job.report', text: 'job.report_text', gives: ['job.gives_chart', 'job.gives_remarks'], steps: [{ label: 'step.count', by: 'app' }, { label: 'step.remarks', by: 'chat' }], opens: 'reports' },
      { id: 'proofread', icon: SpellCheck, title: 'job.proofread', text: 'job.proofread_text', gives: ['job.gives_fixed'], steps: [{ label: 'step.correct', by: 'chat' }], opens: 'proofread' },
    ],
  },
  {
    id: 'own', title: 'start.group_own', icon: LibraryBig, look: 'doc',
    jobs: [
      { id: 'knowledge', icon: LibraryBig, title: 'job.knowledge', text: 'job.knowledge_text', gives: ['job.gives_source'], steps: [{ label: 'step.find', by: 'app' }, { label: 'step.sourced', by: 'chat' }], opens: 'knowledge' },
      { id: 'bots', icon: Bot, title: 'job.bots', text: 'job.bots_text', gives: ['job.gives_bot'], steps: [{ label: 'step.follow', by: 'chat' }], opens: 'bots' },
    ],
  },
  {
    id: 'image', title: 'start.group_image', icon: ImagePlus, look: 'image',
    jobs: [
      { id: 'make-image', icon: ImagePlus, title: 'job.make_image', text: 'job.make_image_text', gives: ['job.gives_image'], steps: [{ label: 'step.draw', by: { family: 'z-image', name: 'Z-Image Turbo' } }], opens: 'make-image' },
      { id: 'edit-image', icon: WandSparkles, title: 'job.edit_image', text: 'job.edit_image_text', gives: ['job.gives_image'], steps: [{ label: 'step.edit', by: H3 }], opens: 'edit-image', bigCard: true },
    ],
  },
  {
    id: 'fashion', title: 'start.group_fashion', icon: Shirt, look: 'fashion',
    jobs: [
      { id: 'try-on', icon: Shirt, title: 'job.try_on', text: 'job.try_on_text', gives: ['job.gives_image'], steps: [{ label: 'step.dress', by: H3 }], opens: 'try-on', bigCard: true },
      { id: 'outfit-video', icon: Clapperboard, title: 'job.outfit_video', text: 'job.outfit_video_text', gives: ['job.gives_video'], steps: [{ label: 'step.film', by: H3 }], opens: 'try-on', bigCard: true },
    ],
  },
];
