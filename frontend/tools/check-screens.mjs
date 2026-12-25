// Opens every screen of the built page in light and dark, wide and small; saves pictures, reports layout faults,
// then goes through the app with a real keyboard. One browser, one page at a time.
// Usage: pnpm run build && node tools/check-screens.mjs [--no-pictures] [--views-only] [--only=part-of-a-name,another] [--part=1/6] [--lang=en] [--look=wide-light]
// With --lang=en: the views in English, in folders of their own. The keyboard is only checked in Vietnamese, because it does the same.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { withBuiltPage } from './built-page-in-browser.mjs';
import { BOTS_VIEWS } from './bots-views.mjs';
import { CHAT_VIEWS } from './chat-views.mjs';
import { checkChat } from './check-chat.mjs';
import { KNOWLEDGE_VIEWS } from './knowledge-views.mjs';
import { MODEL_VIEWS } from './model-views.mjs';
import { checkModels } from './check-models.mjs';
import { PICTURE_VIEWS } from './picture-views.mjs';
import { SPEAK_VIEWS } from './speak-views.mjs';
import { REPORT_VIEWS } from './report-views.mjs';
import { TRANSCRIPT_VIEWS } from './transcript-views.mjs';
import { TRANSLATE_VIEWS } from './translate-views.mjs';
import { checkTranslate } from './check-translate.mjs';
import { WEB_VIEWS } from './web-views.mjs';
import { checkWeb } from './check-web.mjs';
import { WORKFLOW_VIEWS } from './workflow-views.mjs';
import { WELCOME_VIEWS } from './welcome-views.mjs';
import { checkWelcome } from './check-welcome.mjs';
import { checkWorkflows } from './check-workflows.mjs';
import { checkKeyboard } from './check-keyboard.mjs';
import { fakeGoSide } from './fake-go-side.mjs';
import { ENGLISH } from './in-english.mjs';
import { findLayoutFaults } from './find-layout-faults.mjs';

const PICTURES = join(import.meta.dirname, 'pictures');
const SIZES = { wide: [1440, 900], small: [1000, 680] };
const pictures = !process.argv.includes('--no-pictures');

const settings = (section) => async (page) => {
  await page.getByRole('button', { name: 'Cài đặt', exact: true }).click();
  if (section) await page.getByRole('navigation', { name: 'Mục cài đặt' }).getByRole('button', { name: section }).click();
};
const folders = settings('Thư mục được phép');
const network = settings('Nhật ký mạng');
const data = settings('Dữ liệu và dung lượng');
const about = settings('Giới thiệu');
const askDelete = async (page) => {
  await data(page);
  await page.getByRole('button', { name: 'Xoá toàn bộ dữ liệu' }).click();
};
const deleteAll = async (page) => {
  await askDelete(page);
  await page.getByRole('checkbox').click();
  await page.getByRole('button', { name: 'Xoá tất cả' }).click();
};
const remains = { failed: ['app.db', 'models/qwen/model-00001-of-00002.bin'], kept: ['ghi chú của tôi.txt'] };
const empty = { models: 0, recordings: 0, results: 0, pictures: 0, database: 0, logs: 0, others: 0, total: 0 };
const problem = (code, message_vi) => ({ problem: { code, message_vi } });

/** name, what differs on the Go side, how to get there */
const VIEWS = [
  ['start', {}, async () => {}],
  ['start-windows', { os: 'windows' }, async () => {}],
  ['sidebar-other-way', { os: 'windows' }, (page) => page.getByRole('button', { name: /Thu gọn|Mở rộng/ }).click()],
  ['general', {}, settings()],
  ['general-time-zone', {}, async (page) => {
    await settings()(page);
    await page.getByRole('button', { name: /^Múi giờ/ }).click();
  }],
  ['general-failed', { refuse: { 'SettingsService.GetAll': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, settings()],
  ['general-refused', { refuse: { 'SystemService.SetStartAtLogin': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, async (page) => {
    await settings()(page);
    await page.getByRole('switch', { name: 'Tự mở app khi bật máy' }).click();
    await page.getByRole('alert').waitFor();
  }],
  ['about', {}, about],
  ['about-newest', {}, async (page) => {
    await about(page);
    await page.getByRole('button', { name: 'Kiểm tra', exact: true }).click();
    await page.getByText('Bạn đang dùng bản mới nhất.').waitFor();
  }],
  ['about-update', { update: { newest: '0.2.0', size: 88_000_000 } }, about],
  ['about-fetching', { update: { newest: '0.2.0', size: 88_000_000, done: 41_000_000, state: 'fetching' } }, about],
  ['about-ready', { update: { newest: '0.2.0', size: 88_000_000, done: 88_000_000, state: 'ready' } }, about],
  ['about-installing', { os: 'linux', update: { newest: '0.2.0', state: 'installing' } }, about],
  ['about-by-hand', { update: { newest: '0.2.0', itself: false } }, about],
  ['about-trial', { update: { version: '0.0.0-dev', trial: true } }, about],
  ['about-failed', { refuse: { 'UpdateService.Check': 'App chưa xem được có bản mới không. Bạn kiểm tra mạng rồi thử lại nhé.' } }, async (page) => {
    await about(page);
    await page.getByRole('button', { name: 'Kiểm tra', exact: true }).click();
    await page.getByRole('alert').waitFor();
  }],
  ['folders', {}, folders],
  ['folders-empty', { folders: null }, folders],
  ['folders-menu', {}, async (page) => {
    await folders(page);
    await page.getByRole('main').getByRole('button', { name: /Thêm lựa chọn/ }).first().click();
  }],
  ['folders-missing-tooltip', {}, async (page) => {
    await folders(page);
    await page.getByRole('img', { name: /Không tìm thấy/ }).hover();
  }],
  ['folders-remove', {}, async (page) => {
    await folders(page);
    await page.getByRole('main').getByRole('button', { name: /Thêm lựa chọn/ }).last().click();
    await page.getByRole('menuitem', { name: 'Bỏ quyền' }).click();
  }],
  ['folders-added', {}, async (page) => {
    await folders(page);
    await page.getByRole('button', { name: 'Cho phép thêm thư mục' }).click();
    await page.getByRole('status').waitFor();
  }],
  ['data', {}, data],
  ['data-empty', { sizes: empty }, data],
  ['data-support-file', {}, async (page) => {
    await data(page);
    await page.getByRole('button', { name: 'Tạo tệp' }).click();
    await page.getByText(/Không có nội dung tài liệu/).scrollIntoViewIfNeeded();
  }],
  ['data-delete', {}, askDelete],
  ['data-delete-ticked', {}, async (page) => {
    await askDelete(page);
    await page.getByRole('checkbox').click();
  }],
  ['data-delete-refused', { refuse: { 'PrivacyService.DeleteAllData': 'Thư mục này trùng hoặc lồng với một thư mục bạn đã cho phép. Hãy chọn thư mục khác, hoặc thu hồi quyền của thư mục đó trước.' } }, async (page) => {
    await deleteAll(page);
    await page.getByRole('alert').filter({ hasText: 'trùng hoặc lồng' }).waitFor();
  }],
  ['data-deleting', { never: ['PrivacyService.DeleteAllData'] }, deleteAll],
  ['data-deleted', {}, deleteAll],
  ['data-remains', { report: { ...remains, start_at_login: true, quitting: false } }, deleteAll],
  ['network', {}, network],
  ['network-empty-offline', { ledger: [], settings: { 'network.offline_mode': true } }, network],
  ['problem-missing', problem('data_missing', 'Không tìm thấy nơi lưu dữ liệu. Nếu dữ liệu nằm ở ổ cắm ngoài, hãy cắm lại ổ rồi mở lại app.'), async () => {}],
  ['problem-newer', problem('data_newer', 'Dữ liệu này được tạo bởi phiên bản mới hơn. Hãy cập nhật ứng dụng.'), async () => {}],
  ['problem-call-failed', { refuse: { 'SystemService.GetAppInfo': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, async () => {}],
  ...BOTS_VIEWS,
  ...CHAT_VIEWS,
  ...KNOWLEDGE_VIEWS,
  ...MODEL_VIEWS,
  ...PICTURE_VIEWS,
  ...SPEAK_VIEWS,
  ...REPORT_VIEWS,
  ...TRANSLATE_VIEWS,
  ...TRANSCRIPT_VIEWS,
  ...WEB_VIEWS,
  ...WELCOME_VIEWS,
  ...WORKFLOW_VIEWS,
];

const only = process.argv.find((arg) => arg.startsWith('--only='))?.slice(7).split(',') ?? [''];
// Several parts can run at the same time, each in a browser of its own.
const [part, parts] = (process.argv.find((arg) => arg.startsWith('--part='))?.slice(7) ?? '1/1').split('/').map(Number);
const views = VIEWS.filter(([name]) => only.some((piece) => name.includes(piece))).filter((_, i) => i % parts === part - 1);
const look = process.argv.find((arg) => arg.startsWith('--look='))?.slice(7) ?? '';
const faults = [];
let seen = 0;
await withBuiltPage(async (browser, address) => {
  for (const [size, [width, height]] of Object.entries(SIZES)) {
    for (const colorScheme of ['light', 'dark']) {
      if (!`${size}-${colorScheme}`.includes(look)) continue;
      const folder = join(PICTURES, `${ENGLISH ? 'en-' : ''}${size}-${colorScheme}`);
      mkdirSync(folder, { recursive: true });
      for (const [name, changes, arrive] of views) {
        seen++;
        const page = await browser.newPage({ viewport: { width, height }, colorScheme, reducedMotion: 'reduce' });
        const report = (text) => faults.push(`${size} ${colorScheme} ${name}: ${text}`);
        page.on('pageerror', (error) => report(`error ${error.message}`));
        const go = fakeGoSide(changes);
        await go.attach(page);
        page.setDefaultTimeout(10_000);
        await page.goto(address);
        try {
          await page.getByRole('contentinfo').waitFor();
          await arrive(page, go.state);
        } catch (error) {
          report(`did not get there: ${error.message.split('\n').slice(0, 4).join(' ').slice(0, 400)}`); // the picture shows how far it came
        }
        await page.evaluate(() => document.fonts.ready);
        await page.waitForTimeout(80);
        (await page.evaluate(findLayoutFaults)).forEach(report);
        if (pictures) await page.screenshot({ path: join(folder, `${name}.jpg`), type: 'jpeg', quality: 85 });
        await page.close();
      }
    }
  }
  if (!ENGLISH && !process.argv.includes('--views-only')) faults.push(...(await checkKeyboard(browser, address)), ...(await checkChat(browser, address)), ...(await checkModels(browser, address)), ...(await checkTranslate(browser, address)), ...(await checkWeb(browser, address)), ...(await checkWelcome(browser, address)), ...(await checkWorkflows(browser, address)));
});
console.log(`${seen} views checked, ${faults.length} faults`);
faults.forEach((fault) => console.log(fault));
process.exitCode = faults.length ? 1 : 0;
