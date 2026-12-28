// The states of the chat screen for check-screens.mjs: name, what differs on the Go side, how to get there.
import { sendEvent } from './fake-chats.mjs';
import { STEP_VIEWS } from './step-views.mjs';

const open = (title) => async (page) => {
  await page.getByRole('region', { name: 'Trò chuyện gần đây' }).getByRole('button', { name: title }).first().click();
};
const fresh = (page) => page.getByRole('button', { name: 'Trò chuyện mới', exact: true }).click();
const piece = (n, more) => ({ session: 'writing', seq: 2, n, text: '', thinking: '', ...more });
const engine = { model: 'm', phase: 'ready', window: 4096, wanted: 8192, cpu_only: true, reduced: true, reason: 'memory' };
const writing = async (page, ...pieces) => {
  await open('Kế hoạch lắp đặt')(page);
  await page.getByRole('button', { name: 'Dừng trả lời' }).waitFor();
  for (const [i, more] of pieces.entries()) await sendEvent(page, 'chat.delta', piece(i + 1, more));
};
const thought = { thinking: 'Người dùng muốn một kế hoạch.\nMình chia theo từng ngày trong tuần.' };
const more = async (page, item) => {
  const row = page.getByRole('button', { name: 'Thêm lựa chọn cho Báo giá lắp cửa nhôm' });
  await row.focus();
  await row.click();
  if (item) await page.getByRole('menuitem', { name: item }).click();
};

const field = (page) => page.getByRole('textbox', { name: 'Tin nhắn' });
const attach = async (page) => {
  const before = await field(page).locator('[data-token]').count();
  await page.getByRole('button', { name: /^Thêm tệp/ }).click();
  await field(page).locator('[data-token]').nth(before).waitFor();
};
const severalFiles = async (page) => {
  await fresh(page);
  await field(page).pressSequentially('So sánh ');
  await attach(page);
  await page.keyboard.type('với ');
  await attach(page);
  await page.keyboard.type('theo cách trong ');
  await attach(page);
};

export const CHAT_VIEWS = [
  ['chat-files-dropped', {}, async (page) => {
    const field = page.getByRole('textbox', { name: 'Tin nhắn' });
    await page.getByRole('button', { name: 'Trò chuyện mới', exact: true }).click();
    await field.pressSequentially('So sánh');
    await sendEvent(page, 'file.dropped', { part: 'chat', files: ['bao-gia-an-khang.xlsx', 'bao-gia-minh-phat.docx', 'hop-dong-thue-van-phong-quan-1-ban-cuoi-cung.pdf'].map((name) => ({ token: name, name })) });
    await field.locator('[data-token]').nth(2).waitFor();
    await page.keyboard.type('giúp mình, bên nào có lợi hơn?');
  }],
  ['chat-file-over', {}, async (page) => { await page.getByRole('button', { name: 'Trò chuyện mới', exact: true }).click(); await page.locator('[data-file-drop-target]').evaluate((zone) => zone.classList.add('file-drop-target-active')); }],
  ['chat-empty', {}, fresh],
  ['chat-draft', {}, async (page) => {
    await fresh(page);
    await page.getByRole('textbox', { name: 'Tin nhắn' }).fill(Array.from({ length: 9 }, (_, i) => `Dòng ${i + 1} của một tin nhắn dài`).join('\n'));
    await page.getByRole('button', { name: 'Suy nghĩ kỹ' }).click();
  }],
  ['chat-file', {}, async (page) => {
    await fresh(page);
    await field(page).pressSequentially('Tóm tắt ');
    await attach(page);
    await page.keyboard.type('giúp mình nhé');
  }],
  ['chat-files', {}, severalFiles],
  ['chat-files-tip', {}, async (page) => (await severalFiles(page), field(page).getByRole('button', { name: /^Tệp Hợp đồng/ }).hover())],
  ['chat-file-menu', {}, async (page) => (await severalFiles(page), field(page).getByRole('button', { name: /^Tệp ghi-chu/ }).click())],
  ['chat-file-reading', { never: ['ChatService.PickFile'] }, async (page) => {
    await fresh(page);
    await field(page).pressSequentially('Tóm tắt ');
    await page.getByRole('button', { name: /^Thêm tệp/ }).click();
    await page.getByText('Đang mở tệp').waitFor();
  }],
  ['chat-file-refused', { refuse: { 'ChatService.PickFile': 'Tệp này có mật khẩu, hoặc là Word, Excel đời cũ (.doc, .xls). Bạn bỏ mật khẩu hoặc lưu lại thành .docx, .xlsx rồi thử lại nhé.' } }, async (page) => {
    await fresh(page);
    await page.getByRole('button', { name: /^Thêm tệp/ }).click();
    await page.getByRole('alert').waitFor();
  }],
  ['chat-file-gone', { refuse: { 'ChatService.SendMessage': { code: 'file_gone', message_vi: 'Bạn hãy chọn lại tệp giúp nhé.' } } }, async (page) => {
    await severalFiles(page);
    await page.keyboard.press('Enter');
    await field(page).getByRole('button', { name: /cần chọn lại/ }).click();
  }],
  ['chat-voice', { never: ['VoiceService.Hear', 'VoiceService.Prepare'] }, async (page) => {
    await fresh(page);
    await page.getByRole('button', { name: 'Nói thay cho gõ' }).click();
    await page.waitForFunction(() => document.querySelectorAll('i[data-voice]').length > 2);
  }],
  ['chat-voice-finishing', { never: ['VoiceService.Hear', 'VoiceService.Prepare'] }, async (page) => {
    await fresh(page);
    await page.getByRole('button', { name: 'Nói thay cho gõ' }).click();
    await page.waitForFunction(() => document.querySelectorAll('i[data-voice]').length > 2);
    await page.getByRole('button', { name: /^Gửi luôn/ }).click();
    await page.getByText('Đang viết lại').waitFor();
  }],
  ['chat-file-sent', {}, open('So sánh hai báo giá')],
  ['chat-picture-sent', {}, async (page) => (await open('Đọc hoá đơn')(page), page.getByRole('img', { name: /^Ảnh/ }).waitFor())],
  ['chat-file-too-long', {}, open('Tóm tắt ghi chú')],
  ['chat-refused', { refuse: { 'ChatService.SendMessage': 'App đang viết một câu trả lời. Bạn chờ xong hoặc bấm dừng nhé.' } }, async (page) => {
    await fresh(page);
    await page.getByRole('textbox', { name: 'Tin nhắn' }).fill('Chào bạn');
    await page.keyboard.press('Enter');
    await page.getByRole('alert').waitFor();
  }],
  ['chat-loading', { never: ['ChatService.GetMessages'] }, open('Báo giá')],
  ['chat-load-failed', { refuse: { 'ChatService.GetMessages': 'Cuộc trò chuyện này không còn nữa.' } }, open('Báo giá')],
  ['chat-markdown', {}, open('Báo giá')],
  ['chat-markdown-top', {}, async (page) => {
    await open('Báo giá')(page);
    await page.getByText('Đã suy nghĩ').click();
    await page.waitForTimeout(500);
    await page.getByText('Viết giúp mình').scrollIntoViewIfNeeded();
  }],
  ['chat-waiting', {}, (page) => writing(page)],
  ['chat-model-loading', {}, async (page) => {
    await writing(page);
    await sendEvent(page, 'engine.state', { ...engine, phase: 'starting' });
  }],
  ['chat-thinking', {}, (page) => writing(page, thought)],
  ['chat-thinking-open', {}, async (page) => {
    await writing(page, thought);
    await page.getByText('Đang suy nghĩ').click();
    await page.waitForTimeout(500);
  }],
  ['chat-writing', {}, (page) => writing(page, thought, { text: '**Thứ hai**: khảo sát tại nhà.\n\n- Đo khung\n- Chụp ả' })],
  ['chat-reduced', {}, async (page) => {
    await open('Báo giá')(page);
    await sendEvent(page, 'engine.state', engine);
    await page.getByRole('note').first().hover();
  }],
  ['chat-stopped', {}, open('Thư gửi')],
  ['chat-cut', {}, open('Tóm tắt')],
  ['chat-save', {}, async (page) => {
    await open('Báo giá')(page);
    await page.getByRole('button', { name: 'Tải câu trả lời về' }).click();
    await page.getByRole('menu').waitFor();
  }],
  ...['no_engine', 'no_model', 'no_look', 'no_memory', 'too_long', 'engine'].map((code) => [`chat-failed-${code}`, {}, open(`Lỗi ${code}`)]),
  ['chat-failed-midway', {}, open('Trả lời dở')],
  ...[['stopped', ''], ['failed', 'no_memory'], ['failed', 'engine']].map(([state, code]) => [`chat-kept-${code || state}`, {}, async (page) => {
    await open('Thư gửi')(page);
    await sendEvent(page, 'chat.changed', { session: 'stopped', seq: 2, state, code, kept: true });
    await page.getByText(/câu trả lời trước vẫn được giữ/).waitFor();
  }]),
  ['chat-not-saved', {}, open('Danh sách vật tư')],
  ['chat-not-saved-refused', { refuse: { 'ChatService.SendMessage': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, async (page) => {
    await open('Danh sách vật tư')(page);
    await page.getByRole('textbox').fill('Còn thiếu gì nữa không?');
    await page.keyboard.press('Enter');
    await page.getByRole('alert').waitFor();
  }],
  ['chat-seen-from', {}, async (page) => {
    await open('Cuộc trò chuyện rất dài')(page);
    await page.getByText('Trợ lý chỉ còn đọc được').scrollIntoViewIfNeeded();
    await page.mouse.move(700, 300);
    await page.mouse.wheel(0, -150);
    await page.getByRole('button', { name: 'Xuống mới nhất' }).waitFor();
    await page.getByText('Trợ lý chỉ còn đọc được').hover();
  }],
  ...STEP_VIEWS,
  ['recent-none', { chats: { sessions: [], messages: {} } }, fresh],
  ['recent-loading', { never: ['ChatService.ListSessions'] }, async () => {}],
  ['recent-failed', { refuse: { 'ChatService.ListSessions': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, async () => {}],
  ['recent-search', {}, async (page) => {
    await page.getByRole('button', { name: 'Tìm cuộc trò chuyện' }).click();
    await page.keyboard.type('bao gia');
  }],
  ['recent-no-match', {}, async (page) => {
    await page.getByRole('button', { name: 'Tìm cuộc trò chuyện' }).click();
    await page.keyboard.type('hợp đồng thuê nhà');
  }],
  ['recent-menu', {}, (page) => more(page)],
  ['recent-rename', {}, (page) => more(page, 'Đổi tên')],
  ['recent-delete', {}, (page) => more(page, 'Xoá')],
].map(([name, changes, arrive]) => [name, changes, async (page) => {
  // The narrow window starts with the folded rail, which has no list of chats.
  const unfold = page.getByRole('button', { name: 'Mở rộng' });
  if (await unfold.count()) await unfold.click();
  await arrive(page);
}]).concat([['chat-rail', {}, async (page) => {
  const fold = page.getByRole('button', { name: 'Thu gọn' });
  if (await fold.count()) await fold.click();
  await page.getByRole('button', { name: 'Trò chuyện', exact: true }).click();
}]]);
