import { useCallback, useState, useSyncExternalStore } from 'react';
import type { AppInfo } from '../api/localai/internal/api';
import type { Bot } from '../api/localai/internal/bots';
import { ApplyTheme, asTheme } from '../lib/apply-theme';
import { languageWasChanged } from '../lib/language';
import { LeaveGuard, useLeaving } from '../lib/leave-guard';
import { OpenFolders } from '../lib/open-folders';
import { OpenModels, OpenPictures } from '../lib/open-models';
import { OpenWebSites } from '../lib/open-web-sites';
import { useSetting } from '../lib/settings-context';
import { BotsProvider } from '../screens/bots/bots-context';
import { BotsScreen } from '../screens/bots/bots-screen';
import { BOTS_LIST, type BotsView } from '../screens/bots/bots-view';
import { ChatProvider } from '../screens/chat/chat-context';
import { ChatScreen } from '../screens/chat/chat-screen';
import { FashionProvider } from '../screens/fashion/fashion-context';
import { FashionScreen } from '../screens/fashion/fashion-screen';
import { KnowledgeProvider } from '../screens/knowledge/knowledge-context';
import { KnowledgeScreen } from '../screens/knowledge/knowledge-screen';
import { KNOWLEDGE_LIST, type KnowledgeView } from '../screens/knowledge/knowledge-view';
import { ModelsScreen } from '../screens/models/models-screen';
import { SpeakProvider } from '../screens/speak/speak-context';
import { SpeakScreen } from '../screens/speak/speak-screen';
import { PicturesProvider } from '../screens/pictures/pictures-context';
import { PicturesScreen } from '../screens/pictures/pictures-screen';
import type { Work } from '../screens/pictures/pictures-store';
import { ReportsProvider } from '../screens/reports/reports-context';
import { ReportsScreen } from '../screens/reports/reports-screen';
import { ReportsStore } from '../screens/reports/reports-store';
import { SettingsScreen, type SectionId } from '../screens/settings/settings-screen';
import { StartScreen } from '../screens/start/start-screen';
import { TranscribeScreen } from '../screens/transcribe/transcribe-screen';
import { TranscriptsProvider } from '../screens/transcribe/transcripts-context';
import { TranslateProvider, type Tab } from '../screens/translate/translate-context';
import { TranslateScreen } from '../screens/translate/translate-screen';
import { WorkflowsProvider } from '../screens/workflows/workflows-context';
import { WorkflowsScreen } from '../screens/workflows/workflows-screen';
import { MEETING_WORKFLOW, PAPERS_WORKFLOW, WORKFLOWS_LIST, type WorkflowsView } from '../screens/workflows/workflows-view';
import { ShellFooter } from './shell-footer';
import { Sidebar, type Place } from './sidebar';

type Page = { place: 'start' } | { place: 'chat' } | { place: 'bots'; view: BotsView } | { place: 'translate' } | { place: 'transcribe' } | { place: 'fashion' } | { place: 'pictures'; work: Work } | { place: 'speak' } | { place: 'knowledge'; view: KnowledgeView } | { place: 'reports' } | { place: 'workflows'; view: WorkflowsView } | { place: 'models' } | { place: 'settings'; section: SectionId };

export function AppShell({ info }: { info: AppInfo }) {
  const [page, setPage] = useState<Page>(() => (languageWasChanged() ? { place: 'settings', section: 'general' } : { place: 'start' }));
  const [session, setSession] = useState<string | null>(null); // kept, so "Trò chuyện" leads back to the open conversation
  const [tab, setTab] = useState<Tab>('text');
  const [think, setThink] = useState(false);
  const [reports] = useState(() => new ReportsStore());
  const editsReport = useSyncExternalStore(reports.subscribe, () => reports.state.view.name === 'edit');
  const theme = asTheme(useSetting('ui.theme'));
  const offlineMode = useSetting('network.offline_mode') === true;
  const leaving = useLeaving();
  const { leave } = leaving;
  const open = useCallback((to: Page) => leave(() => setPage(to)), [leave]); // openModels below is a context value
  const openSettings = (section: SectionId) => open({ place: 'settings', section });
  const openChat = (id: string | null) =>
    leave(() => {
      setSession(id);
      setPage({ place: 'chat' });
    });
  const openModels = useCallback(() => open({ place: 'models' }), [open]);
  const openFolders = useCallback(() => open({ place: 'settings', section: 'folders' }), [open]);
  const openWebSites = useCallback(() => open({ place: 'settings', section: 'web' }), [open]);
  const openPictures = useCallback((need: string) => open(need === 'fashion' ? { place: 'fashion' } : { place: 'pictures', work: need === 'image_edit' ? 'edit' : 'make' }), [open]);
  const openTranslate = (to: Tab) =>
    leave(() => {
      setTab(to);
      setPage({ place: 'translate' });
    });
  const editBot = (start: Bot) => open({ place: 'bots', view: { name: 'edit', start, fromChat: true } });
  const openWorkflow = (view: WorkflowsView) => open({ place: 'workflows', view });
  const openTemplates = () =>
    leave(() => {
      reports.toLibrary();
      setPage({ place: 'reports' });
    });
  const go = (place: Place) => {
    if (place === 'settings') openSettings('general');
    else if (place === 'bots') open({ place, view: BOTS_LIST });
    else if (place === 'knowledge') open({ place, view: KNOWLEDGE_LIST });
    else if (place === 'workflows') openWorkflow(WORKFLOWS_LIST);
    else if (place === 'reports' && page.place === 'reports') openTemplates(); // from another page it leads back to the open report
    else open({ place });
  };
  const chatsGone = (ids: string[]) => setSession((now) => (now && ids.includes(now) ? null : now));
  return (
    <LeaveGuard value={leaving}>
      <BotsProvider>
        <ChatProvider>
          <TranslateProvider><TranscriptsProvider><FashionProvider><PicturesProvider><SpeakProvider><KnowledgeProvider><WorkflowsProvider><ReportsProvider store={reports}>
            <OpenModels value={openModels}><OpenPictures value={openPictures}><OpenFolders value={openFolders}><OpenWebSites value={openWebSites}>
              <ApplyTheme theme={theme} />
              <div className="flex min-h-0 flex-1 gap-2.5 p-2.5 pb-1.5">
                <Sidebar
                  info={info}
                  place={page.place === 'transcribe' || page.place === 'fashion' || page.place === 'pictures' || page.place === 'speak' ? 'start' : page.place}
                  onGo={go}
                  session={page.place === 'chat' ? session : null}
                  onChat={openChat}
                  onDeleted={(id) => chatsGone([id])}
                  narrow={(page.place === 'workflows' && page.view.name === 'edit') || (page.place === 'reports' && editsReport)}
                />
                {page.place === 'start' && <StartScreen os={info.os} onNewChat={() => openChat(null)} onReports={openTemplates} onPapers={() => openWorkflow({ name: 'use', id: PAPERS_WORKFLOW })} onChat={() => open({ place: 'chat' })} onBots={() => go('bots')} onKnowledge={() => go('knowledge')} onTranslate={openTranslate} onTranscribe={() => open({ place: 'transcribe' })} onFashion={() => open({ place: 'fashion' })} onPictures={(work) => open({ place: 'pictures', work })} onSpeak={() => open({ place: 'speak' })} onMeeting={() => openWorkflow({ name: 'use', id: MEETING_WORKFLOW })} onWorkflow={(id, run) => openWorkflow({ name: 'use', id, run })} />}
                {page.place === 'transcribe' && <TranscribeScreen onBack={() => open({ place: 'start' })} />}
                {page.place === 'fashion' && <FashionScreen onBack={() => open({ place: 'start' })} />}
                {page.place === 'speak' && <SpeakScreen onBack={() => open({ place: 'start' })} />}
                {page.place === 'pictures' && <PicturesScreen key={page.work} work={page.work} onWork={(work) => open({ place: 'pictures', work })} onBack={() => open({ place: 'start' })} />}
                {page.place === 'chat' && (
                  <ChatScreen
                    key={session ?? ''}
                    session={session}
                    think={think}
                    onThink={setThink}
                    // Another conversation may have been opened while the first message was on its way.
                    onOpened={(id) => setSession((now) => now ?? id)}
                    onEditBot={editBot}
                  />
                )}
                {page.place === 'bots' && (
                  <BotsScreen
                    view={page.view}
                    onShow={(view) => setPage({ place: 'bots', view })}
                    onNewChat={() => openChat(null)}
                    onBackToChat={() => setPage({ place: 'chat' })}
                    onChatsGone={chatsGone}
                  />
                )}
                {page.place === 'translate' && <TranslateScreen tab={tab} onTab={setTab} />}
                {page.place === 'knowledge' && <KnowledgeScreen view={page.view} onOpen={(view) => open({ place: 'knowledge', view })} />}
                {page.place === 'reports' && <ReportsScreen />}
                {page.place === 'workflows' && <WorkflowsScreen view={page.view} onOpen={openWorkflow} />}
                {page.place === 'models' && <ModelsScreen />}
                {page.place === 'settings' && <SettingsScreen info={info} section={page.section} onSection={openSettings} />}
              </div>
              <ShellFooter session={page.place === 'chat' ? (session ?? '') : null} offlineMode={offlineMode} onOpen={() => openSettings('network')} onOpenAbout={() => openSettings('about')} onOpenModels={openModels} />
            </OpenWebSites></OpenFolders></OpenPictures></OpenModels>
          </ReportsProvider></WorkflowsProvider></KnowledgeProvider></SpeakProvider></PicturesProvider></FashionProvider></TranscriptsProvider></TranslateProvider>
        </ChatProvider>
      </BotsProvider>
    </LeaveGuard>
  );
}
