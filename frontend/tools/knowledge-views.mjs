// The states of the knowledge sets for check-screens.mjs: name, what differs on the Go side, how to get there.
import { sendEvent } from './fake-chats.mjs';
import { fakeKnowledge, LONG_SET, REPLIES, UNREAD } from './fake-knowledge.mjs';

const know = (more) => ({ knowledge: fakeKnowledge(more) });
const button = (page, name) => page.getByRole('button', { name, exact: typeof name === 'string' });
const open = (page) => page.getByRole('navigation').first().getByRole('button', { name: 'Bộ tri thức' }).click();
const enter = (name = 'Vận hành kho') => async (page) => {
  await open(page);
  await button(page, new RegExp(`^${name}`)).click();
  await page.getByRole('heading', { level: 1, name }).waitFor();
};
const then = (first, next) => async (page, state) => {
  await first(page, state);
  await next(page, state);
};
const typeQuestion = async (page, text) => {
  await page.getByRole('textbox', { name: 'Câu hỏi cho bộ này' }).fill(text);
  await page.keyboard.press('Enter');
};
const ask = (text = 'Khi nào phải gọi khách xác nhận địa chỉ?') => then(enter(), async (page) => {
  await typeQuestion(page, text);
  await page.waitForTimeout(150);
});
const search = (text) => then(enter(), async (page) => {
  await button(page, 'Tìm chữ').click();
  await page.keyboard.type(text);
  await page.waitForTimeout(400);
});
const refused = (code, message_vi) => ({ refuse: { 'KnowledgeService.Ask': { code, message_vi } } });
const more = (item) => async (page) => {
  await button(page, 'Thêm lựa chọn cho Vận hành kho').click();
  if (item) await page.getByRole('menuitem', { name: item }).click();
};
const add = (page) => button(page, 'Thêm tài liệu').first().click();

export const KNOWLEDGE_VIEWS = [
  ['knowledge-list', know(), open],
  ['knowledge-empty', know({ sets: [] }), open],
  ['knowledge-list-failed', { refuse: { 'KnowledgeService.List': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, open],
  ['knowledge-create', know(), then(open, (page) => button(page, 'Tạo bộ mới').click())],
  ['knowledge-created', know(), then(open, async (page) => {
    await button(page, 'Tạo bộ mới').click();
    await page.keyboard.type('Nhà cung cấp');
    await page.keyboard.press('Enter');
    await page.getByText('Bộ này chưa có tài liệu nào').waitFor();
  })],
  ['knowledge-set', know(), enter()],
  ['knowledge-set-long-name', know({ sources: { dai: [...UNREAD, ...fakeKnowledge().sources.kho] } }), enter(LONG_SET)],
  ['knowledge-bad-source', know({ sources: { kho: [...UNREAD, ...fakeKnowledge().sources.kho] } }), enter()],
  ['knowledge-only-bad', know({ sources: { kho: UNREAD } }), enter()],
  ['knowledge-adding', { ...know(), never: ['KnowledgeService.AddFiles'] }, then(enter(), async (page) => {
    await add(page);
    await sendEvent(page, 'knowledge.adding', { set: 'kho', name: 'Hội thảo khách hàng miền Nam quý bốn, bản quét đầy đủ cả hai buổi.pdf', file: 3, files: 5 });
  })],
  ['knowledge-adding-first', { ...know(), never: ['KnowledgeService.AddFiles'] }, then(enter('Dự án cửa hàng Quận 7'), async (page) => {
    await add(page);
    await sendEvent(page, 'knowledge.adding', { set: 'trong', name: 'mat-bang.pdf', file: 1, files: 1 });
  })],
  ['knowledge-added', know(), then(enter(), async (page) => {
    await add(page);
    await page.getByRole('status').filter({ hasText: 'Đã thêm' }).waitFor();
  })],
  ['knowledge-asking', { ...know(), never: ['KnowledgeService.Ask'] }, ask()],
  ['knowledge-stopped', { ...know(), never: ['KnowledgeService.Ask'] }, then(ask(), (page) => button(page, 'Dừng trả lời').click())],
  ['knowledge-answer', know(), ask()],
  ['knowledge-citation-tooltip', know(), then(ask(), (page) => button(page, /^Nguồn 3/).hover())],
  ['knowledge-piece', know(), then(ask(), (page) => button(page, /^Nguồn 3/).click())],
  ['knowledge-several', know({ replies: [REPLIES.found, REPLIES.nothing, REPLIES.dropped] }), then(ask(), async (page) => {
    await typeQuestion(page, 'Giá thuê kho năm sau là bao nhiêu?');
    await page.getByText('Không thấy trong bộ này').waitFor();
    await typeQuestion(page, 'Ai phụ trách việc gọi khách, và nếu người đó nghỉ thì ai làm thay trong những ngày cuối năm khi đơn nhiều gấp đôi ngày thường?');
    await page.waitForTimeout(150);
  })],
  ['knowledge-not-found', know({ replies: [REPLIES.nothing] }), ask('Giá thuê kho năm sau là bao nhiêu?')],
  ['knowledge-no-model', { ...know(), ...refused('no_model', 'Trên máy chưa có mô hình nào để làm việc này. Bạn hãy tải một mô hình trước nhé.') }, ask()],
  ['knowledge-no-memory', { ...know(), ...refused('no_memory', 'Máy đang không đủ bộ nhớ trống. Bạn hãy đóng bớt chương trình khác rồi thử lại.') }, ask()],
  ['knowledge-ask-failed', { ...know(), ...refused('engine', 'Mô hình bị lỗi giữa chừng. Bạn thử lại giúp nhé.') }, ask()],
  ['knowledge-question-too-long', know(), then(enter(), (page) => page.getByRole('textbox', { name: 'Câu hỏi cho bộ này' }).fill('Khi nào phải gọi khách xác nhận địa chỉ? '.repeat(52)))],
  ['knowledge-search-start', know(), search('')],
  ['knowledge-search', know(), search('xac nhan dia chi')],
  ['knowledge-search-piece', know(), then(search('xac nhan dia chi'), (page) => page.getByRole('main').getByRole('listitem').last().getByRole('button').click())],
  ['knowledge-search-none', know(), search('khong co chu nay')],
  ['knowledge-menu', know(), then(enter(), more())],
  ['knowledge-rename', know(), then(enter(), more('Đổi tên và mô tả'))],
  ['knowledge-delete', know(), then(enter(), more('Xoá bộ này'))],
  ['knowledge-drop', know(), then(enter(), (page) => button(page, 'Bỏ bang-ke-kho-thang-12.xlsx khỏi bộ').click())],
];
