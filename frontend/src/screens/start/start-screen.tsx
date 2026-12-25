import { Activity, Info, Clapperboard, Shirt, TriangleAlert } from 'lucide-react';
import { useEffect } from 'react';
import type { View } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { LoadFailed } from '../../components/call-state';
import { ListRow } from '../../components/list-row';
import { Note } from '../../components/note';
import { StateIcon } from '../../components/state-icon';
import { PagePanel } from '../../layout/page-panel';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useChatStore } from '../chat/chat-context';
import { isBlank } from '../chat/draft';
import { useFashion } from '../fashion/fashion-context';
import { clipsOf, isWaiting, looksOf } from '../fashion/fashion-store';
import type { Role } from '../models/model-actions';
import { useModels, useModelsStore } from '../models/models-context';
import { tellUnused } from '../models/unused-card';
import { RecordingRow } from '../transcribe/recording-row';
import { useSpeak } from '../speak/speak-context';
import { usePictures } from '../pictures/pictures-context';
import type { Work } from '../pictures/pictures-store';
import { useTranscripts } from '../transcribe/transcripts-context';
import { DocumentRow } from '../translate/document-row';
import { useDocuments, type Tab } from '../translate/translate-context';
import { WorkflowRuns } from '../workflows/workflow-runs';
import { useWorkflows } from '../workflows/workflows-context';
import { isActive } from '../workflows/run-states';
import { FirstStep } from './first-step';
import { JobCard, type JobModel } from './job-card';
import { JOB_GROUPS, jobOn, LOOKS, needsNvidia, type Job, type Opens } from './jobs';

type Props = { os: string; onNewChat: () => void; onReports: () => void; onPapers: () => void; onChat: () => void; onBots: () => void; onKnowledge: () => void; onTranslate: (tab: Tab) => void; onTranscribe: () => void; onMeeting: () => void; onFashion: () => void; onPictures: (work: Work) => void; onSpeak: () => void; onWorkflow: (id: string, run: string) => void };

export function StartScreen({ os, onNewChat, onReports, onPapers, onChat, onBots, onKnowledge, onTranslate, onTranscribe, onMeeting, onFashion, onPictures, onSpeak, onWorkflow }: Props) {
  const store = useModelsStore();
  const chat = useChatStore();
  const view = useModels((state) => state.view);
  useEffect(() => void store.load(), [store]);
  const models = view.status === 'ready' ? view.data.models : null;
  const modelFor = (role: Role) => (view.status === 'ready' ? jobModel(view.data, role) : null);
  const unused = view.status === 'ready' ? tellUnused(view.data.machine) : null;
  // What is typed already stays; the person only adds the text to be checked.
  const proofread = () => {
    if (isBlank(chat.drafts.get('') ?? [])) chat.drafts.set('', [t('job.proofread_ask')]);
    onNewChat();
  };
  // This build may come without the engine for pictures; then the job is only planned.
  const dresses = useFashion(({ view }) => view.status === 'ready' && !!view.data.pack.id);
  const pictures = usePictures().view;
  const can = (work: Work) => pictures.status === 'ready' && !!pictures.data[work].pack.id;
  const speak = useSpeak().view;
  const open: Record<Opens, (() => void) | undefined> = { chat: onChat, bots: onBots, text: () => onTranslate('text'), document: () => onTranslate('document'), transcribe: onTranscribe, meeting: onMeeting, knowledge: onKnowledge, reports: onReports, papers: onPapers, proofread, 'try-on': dresses ? onFashion : undefined, 'make-image': can('make') ? () => onPictures('make') : undefined, 'edit-image': can('edit') ? () => onPictures('edit') : undefined, voice: speak.status === 'ready' && speak.data.pack ? onSpeak : undefined };
  const openOf = (job: Job) => job.opens && open[job.opens];
  const soon = JOB_GROUPS.some(({ jobs }) => jobs.some((job) => !openOf(job) && !needsNvidia(os, job.id)));
  return (
    <PagePanel title={t('start.title')}>
      {view.status === 'failed' && <LoadFailed message={view.message} onRetry={() => void store.load()} />}
      {view.status === 'ready' && !view.data.engine_ready && <Note tone="muted" icon={Info} title={t('models.no_engine_title')}>{t('start.no_engine_text')}</Note>}
      {models && !models.some((model) => model.installed && model.roles.includes('chat')) && <FirstStep model={models.find((model) => model.best_for.includes('chat'))} />}
      <Unfinished onWorkflow={onWorkflow} onFashion={onFashion} />
      <div className="mt-1 flex items-center gap-2.5">
        <h2 className="text-[20px] font-semibold leading-7 tracking-tight">{t('start.ask')}</h2>
        {unused && <StateIcon icon={TriangleAlert} tone="slow" label={`${unused.title}. ${unused.text}`} />}
      </div>
      {JOB_GROUPS.map(({ id, title, icon: Icon, look, jobs }) => (
        <section key={id} aria-labelledby={`jobs-${id}`} className="flex flex-col gap-2.5">
          <h3 id={`jobs-${id}`} className="flex items-center gap-2 text-[15px] font-semibold">
            <Icon className={cn('size-4', LOOKS[look].text)} aria-hidden />
            {t(title)}
          </h3>
          {/* Two or four stand in pairs, so no row ends in a hole. */}
          <div className={cn('grid gap-3', jobs.length % 2 ? 'grid-cols-3' : 'grid-cols-2')}>
            {jobs.map((one) => jobOn(os, one)).map((job) => <JobCard key={job.id} job={job} look={look} modelFor={modelFor} onOpen={openOf(job)} why={needsNvidia(os, job.id) ? t('job.on_nvidia') : undefined} />)}
          </div>
        </section>
      ))}
      {soon && <p className="text-caption text-text-muted">{t('start.soon_text')}</p>}
    </PagePanel>
  );
}

/** The model in use for a kind of work, or the one the app would fetch for it. */
function jobModel({ models, engine_ready }: View, role: Role): JobModel {
  const here = engine_ready ? 'ready' : 'idle';
  const used = models.find((model) => model.used_for.includes(role));
  if (used) return { state: here, model: used };
  const best = models.find((model) => model.best_for.includes(role));
  return best ? { state: best.installed ? here : 'needed', model: best } : { state: 'none' };
}

const UNFINISHED = ['running', 'queued', 'paused', 'interrupted'];

function Unfinished({ onWorkflow, onFashion }: Pick<Props, 'onWorkflow' | 'onFashion'>) {
  const looks = useFashion(looksOf);
  const dressing = looks.some(isWaiting);
  const clips = useFashion(clipsOf);
  const filming = clips.some(isWaiting);
  const list = useDocuments((state) => state.list);
  const sounds = useTranscripts((state) => state.list);
  const items = list.status === 'ready' ? list.data.filter(({ state }) => UNFINISHED.includes(state)) : [];
  const recordings = sounds.status === 'ready' ? sounds.data.filter(({ state }) => UNFINISHED.includes(state)) : [];
  const flows = useWorkflows((state) => state.runs);
  const working = Object.values(flows).flat().filter(({ state }) => isActive(state) || state === 'interrupted');
  if (items.length + recordings.length + working.length === 0 && !dressing && !filming) return null;
  return (
    <Card title={t('start.unfinished')} icon={Activity}>
      <ul>
        {dressing && (
          <li>
            <ListRow icon={Shirt} tone="info" title={t('fashion.unfinished')} detail={t('fashion.made', { n: String(looks.filter(({ picture }) => picture).length), total: String(looks.length) })}>
              <Button size="sm" onClick={onFashion}>{t('fashion.unfinished_open')}</Button>
            </ListRow>
          </li>
        )}
        {filming && (
          <li>
            <ListRow icon={Clapperboard} tone="info" title={t('fashion.film_unfinished')} detail={t('fashion.film_left', { n: String(clips.filter(isWaiting).length) })}>
              <Button size="sm" onClick={onFashion}>{t('fashion.unfinished_open')}</Button>
            </ListRow>
          </li>
        )}
        <WorkflowRuns runs={working} onOpen={onWorkflow} />
        {recordings.map((item) => <RecordingRow key={item.id} item={item} />)}
        {items.map((item) => <DocumentRow key={item.id} item={item} />)}
      </ul>
    </Card>
  );
}
