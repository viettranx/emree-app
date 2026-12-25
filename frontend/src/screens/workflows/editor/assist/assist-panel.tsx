import { Lock, Sparkles, SquarePen, X } from 'lucide-react';
import { use, useEffect } from 'react';
import { Button } from '../../../../components/button';
import { IconButton } from '../../../../components/icon-button';
import { OpenModels } from '../../../../lib/open-models';
import { t } from '../../../../lib/translate';
import { PersonBubble } from '../../../chat/bubbles';
import { useStickToBottom } from '../../../chat/use-stick-to-bottom';
import { useChatBlock, type ChatBlock } from '../../../models/chat-ready';
import { useModelsStore } from '../../../models/models-context';
import type { WorkflowsView } from '../../workflows-view';
import { AssistAnswer } from './assist-answer';
import { AssistBox } from './assist-box';
import { useAssist, useAssistStore } from './assist-context';
import { AssistIdeas } from './assist-ideas';
import type { Said } from './assist-store';
import { Dropped, ProposalCard, TakenCard } from './draft-cards';

type Props = { onOpen: (view: WorkflowsView) => void; onClose: () => void };

/** The assistant beside the canvas. It stands where the settings of a node are otherwise. */
export function AssistPanel({ onOpen, onClose }: Props) {
  const store = useAssistStore();
  const models = useModelsStore();
  const block = useChatBlock();
  const talked = useAssist(({ said, live }) => said.length > 0 || live !== null);
  const { box, content, toBottom } = useStickToBottom();
  useEffect(() => void models.load(), [models]);
  return (
    <aside aria-label={t('assist.title')} className="flex w-[368px] shrink-0 flex-col border-l border-border max-[1180px]:w-[336px]">
      <div className="flex h-12 shrink-0 items-center gap-2 border-b border-border pl-4 pr-2">
        <Sparkles className="size-4 shrink-0 text-accent" aria-hidden />
        <h2 className="min-w-0 flex-1 truncate text-[14px] font-semibold">{t('assist.title')}</h2>
        {talked && <IconButton size="sm" icon={SquarePen} label={t('assist.new_talk')} onClick={store.clear} />}
        <IconButton size="sm" icon={X} label={t('assist.close')} onClick={onClose} />
      </div>
      {block ? <Locked why={block} /> : (
        <>
          <div ref={box} className="relative min-h-0 flex-1 overflow-y-auto px-3.5">
            <div ref={content} role="log" aria-label={t('assist.log')} className="@container flex flex-col gap-2 pb-3 pt-4"><Talk onOpen={onOpen} /></div>
          </div>
          <AssistBox onSent={() => toBottom(false)} />
        </>
      )}
    </aside>
  );
}

function Talk({ onOpen }: { onOpen: Props['onOpen'] }) {
  const said = useAssist((state) => state.said);
  const live = useAssist((state) => state.live);
  const proposal = useAssist((state) => state.proposal);
  if (said.length === 0 && !live) return <AssistIdeas />;
  return (
    <>
      {said.map((one, i) => <One key={i} one={one} newest={i === said.length - 1 && !live} />)}
      {live && <AssistAnswer answer={live} newest />}
      {proposal && !live && <ProposalCard proposal={proposal} onOpen={onOpen} />}
    </>
  );
}

function One({ one, newest }: { one: Said; newest: boolean }) {
  switch (one.kind) {
    case 'person':
      return <div className="mb-2 mt-2 flex justify-end first:mt-0"><PersonBubble>{one.text}</PersonBubble></div>;
    case 'answer':
      return <AssistAnswer answer={one.answer} newest={newest} />;
    case 'taken':
      return <TakenCard draft={one.draft} own={one.own} newest={newest} />;
    case 'dropped':
      return <Dropped />;
  }
}

/** Nothing can answer yet. The canvas works all the same. */
function Locked({ why }: { why: NonNullable<ChatBlock> }) {
  const openModels = use(OpenModels);
  return (
    <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3 px-6 text-center">
      <Lock className="size-7 text-text-muted" aria-hidden />
      <b className="text-[15px] font-semibold">{t(why === 'model' ? 'assist.locked' : 'chat.locked_engine')}</b>
      <p className="text-[13px] text-text-secondary">{t('assist.locked_text')}</p>
      {why === 'model' && <Button variant="primary" onClick={openModels}>{t('assist.locked_go')}</Button>}
    </div>
  );
}
