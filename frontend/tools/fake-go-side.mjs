// Answers the page's calls the way the Go services do. Used only by the picture check; never part of the app.
import { CHANGES_KNOWLEDGE, fakeKnowledge, knowledgeCalls } from './fake-knowledge.mjs';
import { modelCalls, modelsView } from './fake-models.mjs';
import { fakePictures, pictureCalls } from './fake-pictures.mjs';
import { fakeSpeak, speakCalls } from './fake-speak.mjs';
import { fakeReports, reportCalls } from './fake-reports.mjs';
import { fakeTranscripts, transcriptCalls } from './fake-transcripts.mjs';
import { fakeTranslations, translateCalls } from './fake-translate.mjs';
import { BUILT_IN, botCalls, CHANGES_BOTS, IMPORTED, TEMPLATES } from './fake-bots.mjs';
import { CHANGES_RIGHTS, CHANGES_WEB, fakeWeb, rightsOf, webCalls } from './fake-web.mjs';
import { fakeWorkflows, workflowCalls } from './fake-workflows.mjs';
import { ENGLISH, findInEnglish, said } from './in-english.mjs';
import { chatCalls, fakeChats, LONG_NAME, sendEvent } from './fake-chats.mjs';

// A refusal carries Go's empty value: an empty object for these, null or false for the rest.
const STRUCTS = new Set(['SystemService.GetAppInfo', 'UpdateService.Check', 'PrivacyService.GetDataSizes', 'PrivacyService.CreateSupportFile', 'PrivacyService.DeleteAllData', 'ChatService.SendMessage', 'ModelsService.GetModels', 'ChatService.RetryAnswer', 'ChatService.ContinueAnswer', 'TranslateService.GetText', 'TranslateService.GetDocument', 'TranslateService.SaveTerm', 'TranscriptService.Get', 'BotsService.SaveBot', 'BotsService.CopyBot', 'BotsService.ResetBuiltIn', 'BotsService.TryBot', 'BotsService.SaveTemplate', 'KnowledgeService.Create', 'KnowledgeService.Ask', 'ChatService.GetWeb', 'WebService.GetWebAccess']);

/** A person who has been here before: past the first steps, with one model to chat with. */
export function fakeGoSide({ settings, reports, ...changes } = {}) {
  const state = {
    os: 'darwin',
    problem: null,
    refuse: {}, // call name -> message, or { code, message_vi }
    settings: { 'app.language': ENGLISH ? 'en' : 'vi', 'app.welcomed': true, 'app.timezone': 'auto', 'updates.auto_check': true, 'ui.theme': 'system', 'network.offline_mode': false, 'power.cool_runs': true, 'web.explained': false, 'web.enabled': true, 'web.on_in_new_chats': false, 'web.unknown_sites': 'ask', 'web.source': 'auto', 'web.page_size': 'auto', ...settings },
    startAtLogin: false,
    picks: true,
    folders: [
      { id: '1', name: 'Local AI', place: 'Tài liệu › Local AI', mode: 'read_write', state: 'ok' },
      { id: '2', name: 'Hợp đồng', place: 'Tài liệu › Hợp đồng', mode: 'read', state: 'ok' },
      { id: '3', name: 'Hồ sơ nghiệm thu công trình nhà kho Bình Dương giai đoạn hai', place: 'Samsung T7 › Dự án › Hồ sơ nghiệm thu công trình nhà kho Bình Dương giai đoạn hai', mode: 'read', state: 'unavailable' },
    ],
    ledger: [
      ['2026-12-24T20:41:05+07:00', 'web_read', 'vi.wikipedia.org', 640, 48_200, '200'],
      ['2026-12-24T20:41:00+07:00', 'web_search', 'html.duckduckgo.com', 210, 9_100, '200'],
      ['2026-12-22T08:00:00+07:00', 'app_update', 'api.github.com', 0, 2048, '200'],
      ['2026-12-21T09:25:00+07:00', 'model_download', 'huggingface.co', 4100, 5153960755, '200'],
      ['2026-12-21T09:20:00+07:00', 'model_download', 'cas-bridge-direct.xethub-eu.hf.co', 0, 0, 'offline'],
      ['2026-12-21T09:14:00+07:00', 'model_search', 'huggingface.co', 900, 0, 'failed'],
      ['2026-12-20T17:02:00+07:00', 'catalogue', 'example.org', 0, 0, 'refused'],
      ['2025-12-20T17:02:00+07:00', 'catalogue', 'huggingface.co', 0, 312, '503'],
      ['2026-12-20T17:01:00+07:00', 'catalogue', 'huggingface.co', 0, 0, 'sent'],
    ].map(([at, purpose, host, bytes_out, bytes_in, status]) => ({ at, purpose, host, bytes_out, bytes_in, status })),
    sizes: { place: 'Library › Application Support › Emree - Local AI', models: 14_500_000_000, recordings: 1_200_000_000, results: 640_000_000, pictures: 0, database: 12_400_000, logs: 82_000, others: 0, total: 16_352_482_000 },
    report: { failed: [], kept: [], start_at_login: false, quitting: true },
    chats: fakeChats(),
    web: fakeWeb(),
    bots: [BUILT_IN],
    templates: [...TEMPLATES],
    importedBot: IMPORTED, // null: the person cancelled
    attachments: ['bao-gia-thang-12.docx', LONG_NAME, 'ghi-chu.md'], // what the dialog gives, one after the other
    models: modelsView({ changes: { 'gemma-4-e2b-q4': { installed: true, used_for: ['chat'] } } }),
    translate: fakeTranslations(),
    transcripts: fakeTranscripts(),
    pictures: fakePictures(),
    speak: fakeSpeak(),
    workflows: fakeWorkflows(),
    knowledge: fakeKnowledge(),
    reports: fakeReports(reports),
    imported: { models: ['sea-lion-v5-9b-q4'], unknown: 2 }, // null: the person cancelled
    said: [], // the answers to steps that waited
    opened: [], // files
    never: [], // calls that do not answer
    quit: false,
    ...changes,
  };
  const folder = (id) => state.folders.find((one) => one.id === id);
  const calls = {
    'SystemService.GetAppInfo': () => ({ name: 'Emree - Local AI', version: '0.1.0', os: state.os, problem: state.problem }),
    'UpdateService.Status': () => ({ version: '0.1.0', newest: '', state: '', size: 0, done: 0, itself: true, trial: false, ...state.update }),
    'UpdateService.Check': () => ({ version: '0.1.0', newest: '', state: '', size: 0, done: 0, itself: true, trial: false, ...state.update }),
    'SystemService.GetStartAtLogin': () => state.startAtLogin,
    'SystemService.SetStartAtLogin': (on) => (state.startAtLogin = on),
    'SettingsService.GetAll': () => state.settings,
    'SettingsService.Set': (key, value) => ((state.settings[key] = value), true),
    'FilesService.CheckGrants': () => state.folders,
    'FilesService.PickAndGrantFolder': (mode) => state.picks && !!state.folders.push({ id: '9', name: 'Báo giá', place: 'Tải về › Báo giá', mode, state: 'ok' }),
    'FilesService.SetGrantMode': (id, mode) => ((folder(id).mode = mode), true),
    'FilesService.RevokeGrant': (id) => ((state.folders = state.folders.filter((one) => one.id !== id)), true),
    'PrivacyService.GetNetLedger': () => state.ledger,
  };
  Object.assign(calls, chatCalls(state), webCalls(state), botCalls(state), modelCalls(state), translateCalls(state), transcriptCalls(state), pictureCalls(state), speakCalls(state), workflowCalls(state), knowledgeCalls(state), reportCalls(state), {
    'SystemService.Quit': () => (state.quit = true),
    'PrivacyService.GetDataSizes': () => state.sizes,
    'PrivacyService.CreateSupportFile': () => ({
      path: 'support/support-20261222-160501.zip',
      about: { app_version: '0.0.0-dev', os: state.os, arch: 'arm64', schema_version: 1, counts: {} },
      items: [{ name: 'about.json', bytes: 412 }, { name: 'app.log', bytes: 81_200 }, { name: 'app.log.1', bytes: 1_048_000 }],
    }),
    'PrivacyService.DeleteAllData': () => state.report,
  });
  const answer = (name, args) => {
    const refused = state.refuse[name];
    if (refused) return { ok: false, data: STRUCTS.has(name) ? {} : null, error: typeof refused === 'string' ? { code: 'refused', message_vi: refused } : refused };
    return { ok: true, data: calls[name](...args), error: null };
  };
  const attach = async (page) => {
    findInEnglish(page);
    if (ENGLISH) await page.addInitScript(() => localStorage.setItem('language', 'en')); // as the app remembers it
    return page.route('**/wails/**', async (route) => {
      const body = route.request().postDataJSON?.();
      const full = body?.args?.methodName;
      if (!full) return route.fulfill({ status: 200, body: '' });
      const name = full.replace('localai/internal/api.', '');
      if (!calls[name]) return route.fulfill({ status: 422, body: `no such call: ${full}` });
      if (state.never.includes(name)) return;
      await route.fulfill({ json: said(answer(name, body.args.args)) });
      if (CHANGES_BOTS.has(name) && !state.refuse[name]) await sendEvent(page, 'bots.changed', null);
      if (CHANGES_WEB.has(name) && !state.refuse[name]) await sendEvent(page, 'web.changed', null);
      if (CHANGES_RIGHTS.has(name) && !state.refuse[name]) await sendEvent(page, 'chat.web', rightsOf(state, body.args.args[0]));
      if (CHANGES_KNOWLEDGE.has(name) && !state.refuse[name]) await sendEvent(page, 'knowledge.changed', { set: name.endsWith('Create') ? '' : body.args.args[0] });
    });
  };
  return { state, attach };
}
