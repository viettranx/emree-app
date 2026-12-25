// The web in a chat and in the settings, for check-screens.mjs: name, what differs on the Go side, how to get there.
import { BUILT_IN } from './fake-bots.mjs';
import { sendEvent } from './fake-chats.mjs';
import { WEB_STEPS as S } from './fake-web.mjs';

const unfolded = async (page) => {
  const unfold = page.getByRole('button', { name: 'Mở rộng' });
  if (await unfold.count()) await unfold.click();
};
const open = (title) => async (page) => {
  await unfolded(page);
  await page.getByRole('region', { name: 'Trò chuyện gần đây' }).getByRole('button', { name: title }).first().click();
};
const globe = (page) => page.getByRole('button', { name: 'Dùng web', exact: true });
const fresh = async (page) => {
  await unfolded(page);
  await page.getByRole('button', { name: 'Trò chuyện mới', exact: true }).click();
  await page.getByRole('textbox', { name: 'Tin nhắn' }).waitFor();
};
const live = (on, ...steps) => async (page) => {
  await open('So sánh RTX')(page);
  await page.getByRole('button', { name: 'Dừng trả lời' }).waitFor();
  if (on) await sendEvent(page, 'chat.web', { session: 'web_live', on, sites: [] });
  for (const step of steps) await sendEvent(page, 'chat.step', { session: 'web_live', seq: 2, step });
};
const past = (title, ...names) => async (page) => {
  await open(title)(page);
  for (const name of names) await page.getByRole('main').locator('summary').filter({ hasText: name }).first().click();
  await page.waitForTimeout(300);
};
const settings = async (page) => {
  await page.getByRole('button', { name: 'Cài đặt', exact: true }).click();
  await page.getByRole('navigation', { name: 'Mục cài đặt' }).getByRole('button', { name: 'Trang web' }).click();
  await page.getByRole('heading', { name: 'Trang bị chặn' }).waitFor();
};
const press = (name) => async (page) => (await settings(page), page.getByRole('button', { name, exact: true }).click());
const advanced = async (page) => {
  await press('Nâng cao')(page);
  await page.getByText('Đọc tối đa mỗi trang').first().scrollIntoViewIfNeeded();
  await page.getByText('Trang dài hơn').scrollIntoViewIfNeeded();
};
const sites = (title) => async (page) => {
  await open(title)(page);
  await page.getByRole('button', { name: 'Trang web được mở' }).click();
  await page.getByRole('dialog').getByText(/danh sách được phép|hỏi bạn trước/).waitFor();
};

export const WEB_VIEWS = [
  ['web-off', {}, async (page) => (await fresh(page), await globe(page).hover(), await page.getByRole('tooltip').waitFor())],
  ['web-on-first', {}, async (page) => (await fresh(page), await globe(page).click(), await page.getByText('Đã hiểu').waitFor())],
  ['web-on-by-setting', { settings: { 'web.on_in_new_chats': true } }, fresh],
  ['web-disabled', { settings: { 'web.enabled': false } }, fresh],
  ['web-no-files-bot', { bots: [{ ...BUILT_IN, access: 'none' }] }, fresh],
  ['web-offline-mode', { settings: { 'network.offline_mode': true, 'web.on_in_new_chats': true } }, async (page) => (await fresh(page), await globe(page).hover())],
  ['web-ask-search', {}, live(false, S.search)],
  ['web-ask-read-off', {}, live(false, S.readOff)],
  ['web-ask-site', {}, live(true, S.found, S.read, S.newSite)],
  ['web-ask-made', {}, live(true, S.found, S.read, S.made)],
  ['web-ask-files', {}, live(true, S.file, S.afterFiles)],
  ['web-searching', {}, live(true, S.searching)],
  ['web-reading', {}, live(true, S.found, S.read, S.reading)],
  ['web-writing', {}, async (page) => {
    await live(true, S.found, S.read)(page);
    await sendEvent(page, 'chat.delta', { session: 'web_live', seq: 2, n: 1, text: 'RTX 5070 dùng bộ nhớ GDDR7. [1] Còn RTX 40', thinking: '', calling: '' });
  }],
  ['web-working-elsewhere', {}, async (page) => (await live(false, S.found, S.reading)(page), await page.getByRole('button', { name: 'Bắt đầu', exact: true }).click())],
  ['web-answer', {}, open('Card RTX 5070')],
  ['web-not-searched', {}, open('Nói là đã tìm')],
  ['web-answer-open', {}, past('Card RTX 5070', 'Đã làm 4 bước', 'Đã tìm', 'en.wikipedia.org')],
  ['web-answer-tip', {}, async (page) => (await open('Bộ nhớ của RTX')(page), await page.getByRole('group', { name: 'Nguồn' }).getByRole('button').hover(), await page.getByRole('tooltip').waitFor())],
  ['web-sites', {}, sites('Card RTX 5070')],
  ['web-sites-globe-off', {}, sites('Bộ nhớ của RTX')],
  ['web-denied', {}, open('Từ chối tìm')],
  ['web-closed', {}, open('Trang không đọc')],
  ['web-lan', {}, open('Đọc trang trong')],
  ['web-no-net', {}, open('Tìm khi không')],
  ['web-failed-all', {}, async (page) => {
    await past('Mọi lý do trên web', 'Đã làm 18 bước')(page);
    await page.getByText('Chưa đọc được trang').nth(3).scrollIntoViewIfNeeded();
  }],
  ['web-failed-all-end', {}, past('Mọi lý do trên web', 'Đã làm 18 bước', 'Đã tìm')],
  ['settings-web', {}, settings],
  ['settings-web-empty', { web: { chats: {}, groups: [], blocked: [], sources: [] } }, settings],
  ['settings-web-failed', { refuse: { 'WebService.GetWebAccess': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, async (page) => {
    await page.getByRole('button', { name: 'Cài đặt', exact: true }).click();
    await page.getByRole('navigation', { name: 'Mục cài đặt' }).getByRole('button', { name: 'Trang web' }).click();
    await page.getByText('Có lỗi ngoài dự kiến').waitFor();
  }],
  ['settings-web-advanced', {}, advanced],
  ['settings-web-brave', { settings: { 'web.source': 'brave' } }, advanced],
  ['settings-web-source', {}, async (page) => (await advanced(page), await page.getByRole('button', { name: /^Nguồn tìm kiếm/ }).click())],
  ['settings-web-add', {}, press('Thêm trang')],
  ['settings-web-bad', { refuse: { 'WebService.AllowSite': { code: 'site_local', message_vi: 'Đây là địa chỉ trong mạng nội bộ nên không dùng được.' } } }, async (page) => {
    await press('Thêm trang')(page);
    await page.keyboard.type('192.168.1.1');
    await page.keyboard.press('Enter');
    await page.getByRole('alert').waitFor();
  }],
  ['settings-web-block', {}, press('Chặn trang')],
  ['settings-web-remove', {}, press('Bỏ nvidia.com')],
  ['settings-web-unblock', {}, press('Bỏ chặn facebook.com')],
  ['settings-web-reset', {}, press('Khôi phục danh sách gốc')],
];
