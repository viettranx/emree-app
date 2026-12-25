// Pictures of the real screens to show to others, with invented data and an RTX 5070.
// Usage: pnpm run build && node tools/take-share-pictures.mjs <folder> <folder-with-report-pages> [part-of-a-name]
// The report pages are kinh-doanh.html and quang-cao.html, saved from the app itself.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { press, say } from './assist-views.mjs';
import { BOTS_VIEWS } from './bots-views.mjs';
import { withBuiltPage } from './built-page-in-browser.mjs';
import { english, tell } from './fake-assistant.mjs';
import { sendEvent } from './fake-chats.mjs';
import { fakeGoSide } from './fake-go-side.mjs';
import { fakeKnowledge } from './fake-knowledge.mjs';
import { opened } from './fake-reports.mjs';
import { fakeTranscripts } from './fake-transcripts.mjs';
import { fakeTranslations } from './fake-translate.mjs';
import { ALL_READY, fakeWorkflows, mine, RUNS } from './fake-workflows.mjs';
import { KNOWLEDGE_VIEWS } from './knowledge-views.mjs';
import { REPORT_VIEWS } from './report-views.mjs';
import * as data from './share-data.mjs';
import { TRANSCRIPT_VIEWS } from './transcript-views.mjs';
import { TRANSLATE_VIEWS } from './translate-views.mjs';
import { WELCOME_VIEWS } from './welcome-views.mjs';
import { edit, WORKFLOW_VIEWS } from './workflow-views.mjs';

const [folder, reportPages, only = ''] = process.argv.slice(2);
const VIEWS = new Map([...WELCOME_VIEWS, ...TRANSLATE_VIEWS, ...TRANSCRIPT_VIEWS, ...KNOWLEDGE_VIEWS, ...WORKFLOW_VIEWS, ...REPORT_VIEWS, ...BOTS_VIEWS].map(([name, , arrive]) => [name, arrive]));
const as = (name) => VIEWS.get(name) ?? (() => { throw new Error(`no view ${name}`); })();
const report = (name) => readFileSync(join(reportPages, `${name}.html`), 'utf8');

const nav = (name) => (page) => page.getByRole('button', { name, exact: true }).first().click();
const chat = (title) => (page) => page.getByRole('region', { name: 'Trò chuyện gần đây' }).getByRole('button', { name: title }).first().click();
const quotes = chat('So hai báo giá');
const contract = async (page) => {
  await chat('Đổi hạn thanh toán')(page);
  await page.getByRole('button', { name: 'Dừng trả lời' }).waitFor();
  await sendEvent(page, 'chat.step', { session: 'contract', seq: 2, step: data.CHANGE });
};
const documents = async (page) => {
  await nav('Dịch')(page);
  await page.getByRole('radio', { name: 'Tài liệu' }).click();
};
const flows = (more) => ({ workflows: fakeWorkflows({ graphs: [...ALL_READY, mine(), { ...ALL_READY.find(({ id }) => id === 'documents-to-table'), id: 'bills', name: 'Gom hoá đơn cuối tháng' }], ...more }) });
const minutes = async (page) => {
  await as('workflow-done')(page);
  await page.getByRole('button', { name: 'Xem nội dung' }).first().click();
  await page.getByRole('heading', { name: 'Tóm tắt' }).evaluate((one) => one.scrollIntoView({ block: 'start' }));
};
const assist = async (page, state) => {
  await edit('Biên bản họp giao ban')(page);
  await press(page, 'Trợ lý quy trình');
  await say(page, state, 'Làm thêm bản tiếng Anh cho biên bản, để gửi khách bên Singapore');
  await tell(page, state, (graph) => english(graph, data.GEMMA));
};
const charts = async (page, state) => {
  await as('report-page')(page, state);
  await page.frameLocator('iframe').locator('body').evaluate(() => window.scrollTo(0, document.querySelectorAll('section.block')[2].offsetTop - 16));
};
const reports = (more) => ({ reports: more });

/** name, what differs, how to get there, dark */
const PICTURES = [
  ['gioi-thieu', data.fresh(), as('welcome')],
  ['nhan-dien-may-rtx-5070', data.fresh(), as('welcome-machine-nvidia')],
  ['chon-mo-hinh', data.fresh(), as('welcome-model-card')],
  ['man-hinh-bat-dau', {}, async () => {}],
  ['man-hinh-bat-dau-nen-toi', {}, async () => {}, true],
  ['tro-chuyen', {}, quotes],
  ['tro-chuyen-goi-cong-cu', {}, contract],
  ['tro-chuyen-nen-toi', {}, quotes, true],
  ['quan-ly-mo-hinh', {}, nav('Mô hình')],
  ['tai-mo-hinh', { models: data.downloading() }, async (page) => {
    await nav('Mô hình')(page);
    await page.getByText('Đang tải về').last().evaluate((one) => one.scrollIntoView({ block: 'center' }));
  }],
  ['tro-ly-ai', {}, as('bots-list')],
  ['tao-tro-ly', {}, as('bots-editor')],
  ['bo-tri-thuc', {}, as('knowledge-list')],
  ['hoi-bo-tri-thuc', {}, as('knowledge-answer')],
  ['dich-tai-lieu', { translate: fakeTranslations({ documents: data.DOCS }) }, async (page) => {
    await documents(page);
    await sendEvent(page, 'translate.progress', { run: 'running', done: 133, total: 214, fraction: 0.62, problems: 0 });
  }],
  ['dich-tai-lieu-xong', { translate: fakeTranslations({ documents: data.DOC_DONE, result: data.DOC_RESULT }) }, async (page) => {
    await documents(page);
    await page.getByRole('button', { name: /^Kết quả/ }).first().click();
  }],
  ['chep-loi-ghi-am', { transcripts: fakeTranscripts({ list: data.RECORDINGS, text: data.TEXT }) }, as('transcribe')],
  ['ban-chep-loi', { transcripts: fakeTranscripts({ list: [data.RECORDINGS[2]], text: data.TEXT }) }, as('transcribe-text')],
  ['bien-ban-hop', flows({ runs: [{ ...RUNS.done, ...data.RAN }], outputs: { ...fakeWorkflows().outputs, ...data.OUTPUTS } }), minutes],
  ['quy-trinh-co-san', flows(), as('workflow-list')],
  ['sua-quy-trinh', flows(), as('canvas')],
  ['tro-ly-sua-quy-trinh', flows(), assist],
  ['kho-mau-bao-cao', {}, as('report-library')],
  ['nhan-dien-cot-du-lieu', {}, as('report-columns-open')],
  ['bao-cao-kinh-doanh', reports({ sample: report('kinh-doanh') }), as('report-page')],
  ['bao-cao-kinh-doanh-bieu-do', reports({ sample: report('kinh-doanh') }), charts],
  ['bao-cao-quang-cao', reports({ sample: report('quang-cao'), picked: opened({ file: 'Quảng cáo quý 4.xlsx' }), view: { title: 'Báo cáo quảng cáo', dimensions: [{ role: 'channel', name: 'Kênh', values: ['Facebook', 'Google', 'TikTok', 'Zalo'] }] } }), as('report-page')],
  ['sua-mau-bao-cao', {}, as('report-edit')],
];

await withBuiltPage(async (browser, address) => {
  for (const [name, changes, arrive, dark] of PICTURES.filter(([one]) => one.includes(only))) {
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2, colorScheme: dark ? 'dark' : 'light', reducedMotion: 'reduce' });
    const { state, attach } = fakeGoSide({ os: 'windows', models: data.installed(), chats: data.chats(), bots: data.bots(), knowledge: fakeKnowledge({ sets: data.SETS }), load: { cpu: 14, gpu: 63, ram: 41 }, ...structuredClone(changes) });
    try {
      await attach(page);
      await page.goto(address);
      await page.waitForTimeout(300);
      page.setDefaultTimeout(4000);
      await arrive(page, state);
      await page.mouse.move(720, 2);
      await page.waitForTimeout(500);
    } catch (error) {
      console.log(`${name}: ${error.message.split('\n')[0]}`);
    }
    await page.screenshot({ path: join(folder, `${name}.png`) });
    await page.close();
  }
});
