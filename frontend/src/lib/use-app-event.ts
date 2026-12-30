import { Events } from '@wailsio/runtime';
import { useEffect } from 'react';
import type { Step } from '../api/localai/internal/agent';
import type { Status as CUDAStatus } from '../api/localai/internal/cuda';
import type { Progress } from '../api/localai/internal/downloads';
import type { Status as FFmpegStatus } from '../api/localai/internal/ffmpeg';
import type { Gap } from '../api/localai/internal/flow';
import type { Moved } from '../api/localai/internal/fashion';
import type { Answer } from '../api/localai/internal/flow/assist';
import type { Status as UpdateStatus } from '../api/localai/internal/update';
import type { Status as VCStatus } from '../api/localai/internal/vcruntime';
import type { WebState } from '../api/localai/internal/workflows/chat';
import type { DocumentProgress, TextDone, TextPiece } from './translate-events';

/** One small part of an answer. n counts from 1 within an answer. calling comes alone: the tool whose request the model is writing now. */
export type ChatDelta = { session: string; seq: number; n: number; text: string; thinking: string; calling: string };
/** A use of a tool that began or has another state. A new one takes over what was written before it. */
export type ChatStep = { session: string; seq: number; step: Step };
/** An attempt to answer has ended this way; the text has to be loaded. kept: it gave nothing better, so the earlier answer is still there. */
export type ChatChanged = { session: string; seq: number; state: string; code: string; kept: boolean };

/** What happens to a language model that is being opened or closed: EngineState in internal/api/models.go. */
export type EngineState = {
  model: string;
  phase: 'starting' | 'ready' | 'stopped' | 'failed';
  window: number;
  wanted: number;
  cpu_only: boolean;
  /** It runs with less than was asked for, which the person must be told. */
  reduced: boolean;
  reason: string;
};

/** How far a recording is, in internal/workflows/transcribe/desk.go. new: lines that were added. */
export type TranscriptMoved = { id: string; done_ms: number; length_ms: number; new: number };

/** The events of internal/flow/engine.go. progress and fraction go from 0 to 1. */
export type WorkflowRunMoved = { run: string; workflow: string; state: string; code?: string; progress: number };
export type WorkflowNodeMoved = { run: string; node: string; state: string; reason?: Gap; items?: number | null; done: number; failed: number; fraction: number };
/** How far the copy of a chosen file is, in bytes. file counts from 1 to files. */
export type WorkflowCopying = { workflow: string; node: string; name: string; file: number; files: number; done: number; size: number };
export type WorkflowAsking = { run: string; node: string; item: number };

/** The document that is being read into a set. file counts from 1 to files. */
export type KnowledgeAdding = { set: string; name: string; file: number; files: number };

/** The words of the assistant in a report: writing, done or failed. */
export type ReportRemark = { session: string; state: string; code: string };
/** The assistant that changes a template: working, done or failed. */
export type ReportAssistant = { draft: string; state: string; text: string; code: string };
/** Files were dropped on a part of the page that takes them. The page does not learn where they are; a token is handed back to Go. */
export type FileDropped = { part: 'chat' | 'report'; files: { token: string; name: string }[] };

/** The events Go sends, which the binding generator does not describe. */
type AppEvents = {
  'settings.changed': { key: string };
  'grants.changed': null;
  'bots.changed': null;
  'chat.delta': ChatDelta;
  'chat.step': ChatStep;
  'chat.changed': ChatChanged;
  'chat.web': WebState;
  /** Websites, search services or their keys were changed. */
  'web.changed': null;
  'download.progress': Progress;
  'engine.state': EngineState;
  /** A model turned out not to run with its own engine. */
  'models.changed': null;
  'translate.text': TextPiece;
  'translate.text_done': TextDone;
  'translate.progress': DocumentProgress;
  'translate.changed': { run: string };
  'ffmpeg.state': FFmpegStatus;
  'vc.state': VCStatus;
  /** The faster engine for NVIDIA cards. */
  'cuda.state': CUDAStatus;
  'update.state': UpdateStatus;
  'transcript.progress': TranscriptMoved;
  'transcript.changed': { id: string };
  'fashion.step': Moved;
  'fashion.changed': null;
  'speak.changed': null;
  'workflow.run': WorkflowRunMoved;
  'workflow.node': WorkflowNodeMoved;
  'workflow.asking': WorkflowAsking;
  'workflow.copying': WorkflowCopying;
  'workflow.assist': Answer;
  'report.remark': ReportRemark;
  'report.assistant': ReportAssistant;
  'file.dropped': FileDropped;
  'knowledge.adding': KnowledgeAdding;
  /** set is empty for a new one. */
  'knowledge.changed': { set: string };
};

/** useAppEvent runs `handle` when Go sends the event. `handle` must keep its identity between renders. */
export function useAppEvent<Name extends keyof AppEvents>(name: Name, handle: (data: AppEvents[Name]) => void) {
  useEffect(() => Events.On(name, (event: { data: AppEvents[Name] }) => handle(event.data)), [name, handle]);
}
