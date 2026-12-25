// The states of the assistants for check-screens.mjs: name, what differs on the Go side, how to get there.
import { BOTS, BUILT_IN, LAN, OWN_TEMPLATE, TEMPLATES } from './fake-bots.mjs';
import { sendEvent } from './fake-chats.mjs';
import { create as createFile, edit as editFile, step } from './fake-steps.mjs';
import { modelsView } from './fake-models.mjs';

const SEA = 'sea-lion-v5-9b-q4';
const twoModels = () => modelsView({ changes: { 'gemma-4-e2b-q4': { installed: true, used_for: ['chat'] }, [SEA]: { installed: true } } });
const fresh = () => ({ bots: BOTS.map((bot) => ({ ...bot })), models: twoModels() });
const withOwn = () => ({ ...fresh(), templates: [...TEMPLATES.map((one) => (one.id === 'translator' ? { ...one, edited: true } : one)), OWN_TEMPLATE] });
const having = (bot) => ({ ...fresh(), bots: [BUILT_IN, { ...LAN, ...bot }] });

const press = (page, name) => page.getByRole('main').getByRole('button', { name, exact: true }).first().click();
const list = async (page) => {
  await page.getByRole('navigation', { name: 'Điều hướng chính' }).getByRole('button', { name: 'Trợ lý', exact: true }).click();
  await page.getByRole('main').getByRole('listitem').first().waitFor();
};
const menu = (name, item) => async (page) => {
  await list(page);
  await page.getByRole('button', { name: `Thêm lựa chọn cho ${name}`, exact: true }).click();
  if (item) await page.getByRole('menuitem', { name: item }).click();
};
const editor = async (page) => {
  await list(page);
  await press(page, 'Sửa Cô Lan biên dịch');
  await page.getByRole('complementary', { name: 'Thử ngay' }).waitFor();
};
const create = async (page) => (await list(page), await press(page, 'Tạo trợ lý'), await page.getByRole('radio', { name: /Biên dịch viên/ }).waitFor());
const library = async (page) => (await list(page), await page.getByRole('radio', { name: 'Mẫu lời dặn' }).click());
const soul = (page) => page.getByRole('textbox', { name: /^Tính cách/ });
const change = async (page) => (await editor(page), await page.getByRole('textbox', { name: 'Tên trợ lý' }).fill('Cô Lan dịch hợp đồng'));
const faces = (kind) => async (page) => {
  await editor(page);
  await press(page, 'Đổi ảnh');
  if (kind) await page.getByRole('radio', { name: kind, exact: true }).click();
  await page.waitForLoadState('networkidle');
};
const show = (page, text) => page.getByRole('main').getByText(text).first().scrollIntoViewIfNeeded();
const template = (name) => async (page) => (await library(page), await page.getByRole('listitem', { name }).getByRole('button', { name: 'Sửa mẫu' }).click());

const question = 'Dịch giúp em: “Terms and conditions apply.”';
/** Asks in the test panel and gives the name of that answer. */
const ask = async (page) => {
  const asked = page.waitForRequest((request) => request.url().includes('/wails/') && request.postData()?.includes('BotsService.TryBot'));
  await page.getByRole('textbox', { name: 'Nhắn thử…' }).fill(question);
  await page.keyboard.press('Enter');
  return (await asked).postDataJSON().args.args[0];
};
const never = () => ({ ...fresh(), never: ['BotsService.TryBot'] });
const piece = (page, session, n, more) => sendEvent(page, 'chat.delta', { session, seq: 2, n, text: '', thinking: '', ...more });

const trialAsks = (waiting) => async (page) => {
  await editor(page);
  const session = await ask(page);
  await sendEvent(page, 'chat.step', { session, seq: 2, step: waiting });
  await page.getByRole('button', { name: 'Đồng ý', exact: true }).waitFor();
};
/** The choice of folders in the editor. */
const files = (level) => async (page) => {
  await editor(page);
  if (level) await page.getByRole('radio', { name: level, exact: true }).click();
  await page.getByRole('main').getByText('Nâng cao', { exact: true }).scrollIntoViewIfNeeded();
};

const recent = (title) => async (page) => {
  const unfold = page.getByRole('button', { name: 'Mở rộng' });
  if (await unfold.count()) await unfold.click();
  await page.getByRole('region', { name: 'Trò chuyện gần đây' }).getByRole('button', { name: title }).first().click();
};

export const BOTS_VIEWS = [
  ['bots-list', fresh(), list],
  ['bots-one', {}, list],
  ['bots-failed', { ...fresh(), refuse: { 'BotsService.ListBots': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, async (page) => {
    await page.getByRole('navigation', { name: 'Điều hướng chính' }).getByRole('button', { name: 'Trợ lý', exact: true }).click();
    await page.getByRole('alert').waitFor();
  }],
  ['bots-menu', fresh(), menu('Cô Lan biên dịch')],
  ['bots-menu-built-in', fresh(), menu('Trợ lý')],
  ['bots-copied', fresh(), async (page) => (await menu('Cô Lan biên dịch', 'Nhân đôi')(page), await page.getByRole('listitem', { name: 'Cô Lan biên dịch (bản sao)' }).waitFor())],
  ['bots-delete', fresh(), menu('Cô Lan biên dịch', 'Xoá')],
  ['bots-delete-no-chats', fresh(), menu('Bạn học cùng', 'Xoá')],
  ['bots-first', fresh(), menu('Trợ lý', 'Khôi phục như ban đầu')],
  ['bots-import', fresh(), async (page) => (await list(page), await press(page, 'Nhập từ tệp'), await page.getByRole('dialog').waitFor())],
  ['bots-imported', fresh(), async (page) => {
    await list(page);
    await press(page, 'Nhập từ tệp');
    await page.getByRole('button', { name: 'Nhập trợ lý' }).click();
    await page.getByText('Trợ lý mới, chưa được lưu').waitFor();
  }],
  ['bots-create', fresh(), create],
  ['bots-create-blank', fresh(), async (page) => (await create(page), await page.getByRole('radio', { name: /^Trống/ }).click())],
  ['bots-new-draft', fresh(), async (page) => (await create(page), await press(page, 'Tạo trợ lý với lời dặn này'), await page.getByText('Trợ lý mới, chưa được lưu').waitFor())],
  ['bots-editor', fresh(), editor],
  ['bots-editor-built-in', {}, async (page) => (await list(page), await press(page, 'Sửa Trợ lý'))],
  ['bots-editor-end', fresh(), async (page) => (await editor(page), await press(page, 'Nâng cao'), await show(page, 'Xem đúng những gì'))],
  ['bots-editor-calls', fresh(), async (page) => (await editor(page), await page.getByRole('button', { name: /^Tự xưng/ }).click())],
  ['bots-changed', fresh(), change],
  ['bots-too-long', fresh(), async (page) => (await editor(page), await soul(page).fill(`${LAN.soul}\n`.repeat(5)), await show(page, /Bạn rút gọn khoảng/))],
  ['bots-no-name', fresh(), async (page) => (await editor(page), await page.getByRole('textbox', { name: 'Tên trợ lý' }).fill(''))],
  ['bots-model-gone', having({ model: 'qwen3.5-4b-q4' }), async (page) => (await editor(page), await show(page, 'Tệp trên máy'), await page.getByRole('img', { name: /không còn trên máy/ }).hover())],
  ['bots-model-choice', fresh(), async (page) => (await editor(page), await show(page, 'Tệp trên máy'), await page.getByRole('button', { name: /^Mô hình:/ }).click())],
  ['bots-files', fresh(), files()],
  ['bots-files-read', fresh(), files('Chỉ đọc')],
  ['bots-files-off', fresh(), files('Không mở')],
  ['bots-files-picked', having({ folders: ['1', '3'] }), files()],
  ['bots-files-last', having({ folders: ['2'] }), files()],
  ['bots-files-gone', having({ folders: ['x'] }), files()],
  ['bots-files-none-allowed', { ...fresh(), folders: [] }, files()],
  ['bots-other-template', fresh(), async (page) => (await editor(page), await press(page, 'Đổi mẫu'))],
  ['bots-undo', fresh(), async (page) => {
    await editor(page);
    await press(page, 'Đổi mẫu');
    await page.getByRole('radio', { name: /Chăm sóc khách hàng/ }).click();
    await page.getByRole('button', { name: 'Dùng mẫu này' }).click();
    await show(page, 'Dựa trên mẫu');
  }],
  ['bots-reset', fresh(), async (page) => (await editor(page), await press(page, 'Khôi phục mẫu'))],
  ['bots-prompt', fresh(), async (page) => {
    await editor(page);
    await press(page, 'Nâng cao');
    await press(page, 'Xem lời dặn đầy đủ');
    await page.getByRole('dialog').getByText('Bạn chạy ngay trên máy').waitFor();
  }],
  ['bots-faces-women', fresh(), faces()],
  ['bots-faces-men', fresh(), faces('Nam')],
  ['bots-faces-mascots', fresh(), faces('Linh vật')],
  ['bots-unsaved', fresh(), async (page) => (await change(page), await page.getByRole('button', { name: 'Trò chuyện', exact: true }).click(), await page.getByRole('dialog').waitFor())],
  ['bots-unsaved-too-long', fresh(), async (page) => (await editor(page), await soul(page).fill(`${LAN.soul}\n`.repeat(5)), await press(page, 'Quay lại'))],
  ['bots-drop', fresh(), async (page) => (await change(page), await press(page, 'Bỏ thay đổi'))],
  ['bots-trial-waiting', never(), async (page) => (await editor(page), await ask(page))],
  ['bots-trial-writing', never(), async (page) => {
    await editor(page);
    const key = await ask(page);
    await piece(page, key, 1, { thinking: 'Câu này hay gặp trong hợp đồng.' });
    await piece(page, key, 2, { text: 'Em có thể viết: “Có áp dụng điều khoản' });
  }],
  ['bots-trial-ask', never(), trialAsks(editFile(1, 'waiting'))],
  ['bots-trial-ask-create', never(), trialAsks(createFile(1, 'waiting'))],
  ['bots-trial-steps', never(), async (page) => {
    await editor(page);
    const session = await ask(page);
    for (const one of [step(1, 'read_file', 'done', { path: 'Hợp đồng/hop-dong-thue-kho-binh-duong.docx', from: 1, to: 20, total: 20 }), editFile(2, 'done'), createFile(3, 'denied'), step(4, 'list_folder', 'running', { path: 'Hợp đồng' })]) await sendEvent(page, 'chat.step', { session, seq: 2, step: one });
  }],
  ['bots-trial-answered', fresh(), async (page) => (await editor(page), await ask(page), await page.getByText('Có áp dụng điều khoản').waitFor())],
  ['bots-trial-refused', { ...fresh(), refuse: { 'BotsService.TryBot': 'App đang viết một câu trả lời. Bạn chờ xong hoặc bấm dừng nhé.' } }, async (page) => (await editor(page), await ask(page), await page.getByRole('alert').waitFor())],
  ['bots-trial-no-model', { ...fresh(), models: modelsView() }, editor],
  ['bots-library', withOwn(), library],
  ['bots-library-end', withOwn(), async (page) => (await library(page), await show(page, 'Tự viết mẫu mới'))],
  ['bots-template-edited', withOwn(), template('Biên dịch viên')],
  ['bots-template-own', withOwn(), template('Tư vấn nội thất')],
  ['bots-template-new', withOwn(), async (page) => (await library(page), await press(page, 'Tự viết mẫu mới'))],
  ['bots-template-restore', withOwn(), async (page) => (await template('Biên dịch viên')(page), await press(page, 'Khôi phục bản gốc'))],
  ['bots-template-delete', withOwn(), async (page) => (await template('Tư vấn nội thất')(page), await press(page, 'Xoá mẫu'))],
  ['bots-chat', having({ model: SEA }), recent('So sánh hai báo giá')],
  ['bots-chat-empty', fresh(), async (page) => (await list(page), await press(page, 'Trò chuyện với Cô Lan biên dịch'))],
  ['bots-chat-picker', fresh(), async (page) => {
    await page.getByRole('button', { name: 'Trò chuyện', exact: true }).click();
    await page.getByRole('radio', { name: 'Bạn học cùng' }).click();
  }],
  ['bots-chat-many', { ...fresh(), bots: [BUILT_IN, ...Array.from({ length: 14 }, (_, i) => ({ ...BOTS[1 + (i % 3)], id: `${i}`, name: i % 4 ? BOTS[1 + (i % 3)].name : 'Người soạn hợp đồng thuê kho cho cả ba' }))] }, (page) => page.getByRole('button', { name: 'Trò chuyện', exact: true }).click()],
];
