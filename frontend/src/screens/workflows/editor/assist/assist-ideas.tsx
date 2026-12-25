import { FileAudio, Languages, ListOrdered, ReceiptText, Wrench, Zap, type LucideIcon } from 'lucide-react';
import { Button } from '../../../../components/button';
import { t, type TextKey } from '../../../../lib/translate';
import { TextBubble } from '../../../chat/text-bubble';
import { useWorkflows } from '../../workflows-context';
import { useEditor } from '../editor-context';
import { useAssistStore } from './assist-context';

type Ideas = { hello: TextKey; ideas: [LucideIcon, TextKey][] };
const EXPLAIN: [LucideIcon, TextKey] = [ListOrdered, 'assist.idea_explain'];
const TRANSLATE: [LucideIcon, TextKey] = [Languages, 'assist.idea_translate'];
const NEW: Ideas = { hello: 'assist.hello_new', ideas: [[ReceiptText, 'assist.idea_bills'], [FileAudio, 'assist.idea_minutes'], [Languages, 'assist.idea_folder']] };
const FAILED: Ideas = { hello: 'assist.hello_failed', ideas: [[Wrench, 'assist.idea_why_failed'], EXPLAIN] };
const WRONG: Ideas = { hello: 'assist.hello_wrong', ideas: [[Wrench, 'assist.idea_why_wrong'], EXPLAIN] };
const USUAL: Ideas = { hello: 'assist.hello', ideas: [EXPLAIN, TRANSLATE, [Zap, 'assist.idea_shorter']] };

/** Before the first word: what can be asked of a workflow as it is now. */
export function AssistIdeas() {
  const store = useAssistStore();
  const empty = useEditor((state) => state.history.now.nodes.length === 0);
  const wrong = useEditor((state) => state.problems.some((one) => !one.warning));
  const run = useEditor((state) => state.run);
  const failed = useWorkflows(({ views }) => !!run && (views[run]?.errors?.length ?? 0) > 0);
  const { hello, ideas } = empty ? NEW : failed ? FAILED : wrong ? WRONG : USUAL;
  return (
    <>
      <TextBubble text={t(hello)} />
      <div className="flex flex-col items-start gap-2">
        {ideas.map(([Icon, text]) => <Button key={text} icon={Icon} className="[&>svg]:text-accent" onClick={() => void store.ask(t(text), [])}>{t(text)}</Button>)}
      </div>
    </>
  );
}
