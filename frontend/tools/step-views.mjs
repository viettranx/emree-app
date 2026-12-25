// What an assistant does with files, in the chat, for check-screens.mjs: name, what differs on the Go side, how to get there.
import { BUILT_IN } from './fake-bots.mjs';
import { sendEvent } from './fake-chats.mjs';
import { create, edit, running, step } from './fake-steps.mjs';

const open = (title) => (page) => page.getByRole('region', { name: 'Trò chuyện gần đây' }).getByRole('button', { name: title }).first().click();
const fresh = (page) => page.getByRole('button', { name: 'Trò chuyện mới', exact: true }).click();
const done = ({ ...one }) => ({ ...one, state: 'done' });
const live = async (page, ...steps) => {
  await open('Sửa phụ lục')(page);
  await page.getByRole('button', { name: 'Dừng trả lời' }).waitFor();
  for (const one of steps) await sendEvent(page, 'chat.step', { session: 'steps_live', seq: 2, step: one });
};
const piece = (page, more) => sendEvent(page, 'chat.delta', { session: 'steps_live', seq: 2, n: 1, text: '', thinking: '', calling: '', ...more });
const unfold = (title, ...names) => async (page) => {
  await open(title)(page);
  for (const name of names) await page.getByRole('main').locator('summary').filter({ hasText: name }).first().click();
  await page.waitForTimeout(300);
};
const button = (page) => page.getByRole('button', { name: 'Thư mục trợ lý được mở' });
const menu = async (page) => (await fresh(page), await button(page).click(), await page.getByRole('menu').waitFor());
const having = (bot) => ({ bots: [{ ...BUILT_IN, ...bot }] });
const many = Array.from({ length: 9 }, (_, i) => ({ id: `${i}`, name: `Hồ sơ dự án nhà kho số ${i + 1}`, place: `Tài liệu › Dự án › Hồ sơ dự án nhà kho số ${i + 1}`, mode: i % 3 ? 'read_write' : 'read', state: 'ok' }));

export const STEP_VIEWS = [
  ['chat-steps-running', {}, (page) => live(page, done(running.look), done(running.search), running.read)],
  ['chat-steps-clock', {}, (page) => live(page, step(1, 'get_time', 'done', { detail: '2026-12-25T20:15:00+07:00' }), step(2, 'get_time', 'running'))],
  ['chat-steps-next', {}, (page) => live(page, { ...done(running.look), thinking: 'Xem có những tệp nào.' })],
  ['chat-steps-calling', {}, async (page) => (await live(page, done(running.look)), await piece(page, { calling: 'create_file' }))],
  ['chat-ask-edit', {}, (page) => live(page, done(running.look), { ...edit(2, 'waiting'), text: 'Mình thấy điều khoản này ở dòng 42.' })],
  ['chat-ask-create', {}, (page) => live(page, create(1, 'waiting'))],
  ['chat-ask-elsewhere', {}, async (page) => (await live(page, edit(1, 'waiting')), await open('Báo giá')(page))],
  ['chat-ask-rail', {}, async (page) => {
    await live(page, edit(1, 'waiting'));
    await page.getByRole('button', { name: 'Cài đặt', exact: true }).click();
    await page.getByRole('button', { name: 'Thu gọn' }).click();
  }],
  ['chat-ask-off-screen', {}, async (page) => {
    await live(page, done(running.look), { ...create(2, 'waiting'), text: 'Một đoạn.\n\n'.repeat(14) });
    await page.mouse.move(700, 300);
    await page.mouse.wheel(0, -900);
    await page.getByRole('button', { name: 'Đang chờ bạn đồng ý' }).last().waitFor();
  }],
  ['chat-steps-few', {}, open('Đổi giờ họp')],
  ['chat-steps-few-open', {}, unfold('Đổi giờ họp', 'Đã đọc tệp', 'Đã sửa tệp')],
  ['chat-steps-many', {}, open('So sánh các hợp đồng')],
  ['chat-steps-many-open', {}, unfold('So sánh các hợp đồng', 'Đã làm 4 bước', 'Đã xem thư mục', 'Đã tìm')],
  ['chat-steps-denied', {}, unfold('Lưu bản tóm tắt', 'Bạn từ chối')],
  ['chat-steps-failed', {}, unfold('Tìm bảng lương', 'Chưa đọc được', 'Chưa sửa được')],
  ['chat-steps-failed-all', {}, async (page) => {
    await unfold('Mọi lý do', 'Đã làm 13 bước')(page);
    for (const pill of await page.getByRole('main').locator('summary').filter({ hasText: 'Chưa' }).all()) await pill.click();
    await page.waitForTimeout(300);
  }],
  ['chat-steps-stopped', {}, open('Đọc hết các hợp đồng')],
  ['chat-folders-tip', {}, async (page) => (await fresh(page), await button(page).hover(), await page.getByRole('tooltip').waitFor())],
  ['chat-folders-menu', {}, menu],
  ['chat-folders-many', { folders: many }, menu],
  ['chat-folders-picked', having({ folders: ['1'] }), menu],
  ['chat-folders-none', { folders: [] }, menu],
  ['chat-folders-off', having({ access: 'none' }), fresh],
];
