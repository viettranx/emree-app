// Conversations for the fake Go side, one for each way an answer can look.
import { said } from './in-english.mjs';
import { STEP_CHATS } from './fake-steps.mjs';
import { WEB_CHATS } from './fake-web.mjs';

const at = '2026-12-20T09:14:00+07:00';
const file = (name, folder = 'Downloads') => ({ name, path: `/Users/lan/${folder}/${name}`, size: 48_200, is_picture: /\.(png|jpe?g|webp)$/i.test(name) });
const PICTURE = `data:image/svg+xml,${encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="620" height="750"><rect width="620" height="750" fill="#fdfcf8"/><text x="150" y="90" font-size="32">HOÁ ĐƠN BÁN HÀNG</text></svg>')}`;
export const LONG_NAME = 'Hợp đồng thuê kho Bình Dương giai đoạn hai, bản sửa lần ba ngày 12 tháng 12.docx';
const ask = (seq, text, files = []) => ({ seq, role: 'user', state: 'done', text, thinking: '', code: '', model: '', files, seen_from: 1, created_at: at });
const reply = (seq, more = {}) => ({ seq, role: 'assistant', state: 'done', text: '', thinking: '', code: '', model: 'm', steps: null, seen_from: 1, tokens_in: 1284, tokens_out: 356, tokens_per_s: 42.37, created_at: at, ...more });

export const MARKDOWN = `## Báo giá lắp cửa nhôm

Tổng cộng **24.500.000 đ**, đã gồm *công lắp* và ~~phí vận chuyển~~. Các bước:

1. Khảo sát và đo tại nhà
2. Đặt nhôm, kính
   - Nhôm hệ 55
   - Kính cường lực \`8 ly\`
3. Lắp trong hai ngày

- [x] Đã đo
- [ ] Chưa cọc

| Hạng mục | Số lượng | Đơn giá | Thành tiền |
|---|:-:|--:|--:|
| Cửa đi chính | 1 | 9.500.000 | 9.500.000 |
| Cửa sổ phòng ngủ | 3 | 5.000.000 | 15.000.000 |

> Giá có hiệu lực trong 15 ngày.

\`\`\`js
const total = items.reduce((sum, { count, price }) => sum + count * price, 0); // cộng tất cả các hạng mục rồi mới tính thuế giá trị gia tăng
\`\`\`

---

Xem thêm [bảng màu](https://example.com/mau) <img src=x onerror=alert(1)>`;

const question = 'Viết giúp mình báo giá lắp cửa nhôm cho nhà anh Hùng nhé.';
const thinking = 'Người dùng cần một báo giá.\nMình nên liệt kê hạng mục, số lượng, đơn giá rồi cộng lại, sau đó ghi thời hạn hiệu lực.';
const long = Array.from({ length: 40 }, (_, i) => [
  ask(2 * i + 1, `Câu hỏi số ${i + 1}: cần chuẩn bị gì trước khi lắp cửa?`),
  reply(2 * i + 2, { text: `Bạn chuẩn bị giúp mình **ba việc**:\n\n- Dọn chỗ trống quanh khung cửa\n- Báo ban quản lý toà nhà\n- Kiểm tra ổ điện gần đó`, seen_from: i === 39 ? 77 : 1 }),
]).flat();

const CHATS = {
  markdown: ['Báo giá lắp cửa nhôm', [ask(1, question), reply(2, { text: MARKDOWN, thinking })]],
  writing: ['Kế hoạch lắp đặt tuần sau', [ask(1, question), reply(2, { state: 'writing' })]],
  stopped: ['Thư gửi khách hàng', [ask(1, question), reply(2, { state: 'stopped', text: 'Kính gửi anh Hùng, bên em xin gửi' })]],
  cut: ['Tóm tắt biên bản', [ask(1, question), reply(2, { state: 'cut', text: 'Biên bản gồm các phần sau: phần một nói về' })]],
  ...Object.fromEntries(['no_engine', 'no_model', 'no_look', 'no_memory', 'too_long', 'engine'].map((code) => [code, [`Lỗi ${code}`, [ask(1, question), reply(2, { state: 'failed', code })]]])),
  broken: ['Trả lời dở rồi lỗi', [ask(1, question), reply(2, { state: 'failed', code: 'engine', text: 'Bên em xin gửi báo giá như sau' })]],
  unsaved: ['Danh sách vật tư', [ask(1, question), reply(2, { code: 'not_saved', text: 'Bạn cần chuẩn bị: nhôm hệ 55, kính cường lực 8 ly, keo và ốc vít.' })]],
  files: ['So sánh hai báo giá', [ask(1, 'So sánh [[file:1]] với [[file:2]] rồi cho mình biết bên nào rẻ hơn, còn [[file:3]] thì bỏ qua.', [file('bao-gia-thang-12.xlsx'), file(LONG_NAME, 'Desktop/Hồ sơ nhà cung cấp Minh Phát')]), reply(2, { text: 'Bên Minh Phát rẻ hơn 2.400.000 đ.' })]],
  pictures: ['Đọc hoá đơn', [ask(1, 'Hoá đơn [[file:1]] tổng bao nhiêu?', [file('hoa-don-thang-11.jpg')]), reply(2, { text: 'Tổng thanh toán là **46.931.400 đ**, đã gồm thuế GTGT 8%.\n\nTrân trọng,\nTrợ lý\nPhòng Kế toán' })]],
  file_only: ['Tóm tắt ghi chú', [ask(1, '[[file:1]]', [file('ghi-chu.md')]), reply(2, { state: 'failed', code: 'too_long' })]],
  long: ['Cuộc trò chuyện rất dài về việc chuẩn bị lắp cửa cho cả toà nhà', long],
  ...Object.fromEntries(Object.entries(STEP_CHATS).map(([id, [title, more, steps]]) => [id, [title, [ask(1, 'Bạn xem các hợp đồng rồi sửa hạn thanh toán thành 30 ngày giúp mình.'), reply(2, { ...more, steps })]]])),
  ...Object.fromEntries(Object.entries(WEB_CHATS).map(([id, [title, more, steps]]) => [id, [title, [ask(1, 'Card RTX 5070 khác RTX 4070 chỗ nào? Tìm trên web giúp mình.'), reply(2, { ...more, steps })]]])),
};

// An assistant that only some views have. Without it these belong to the one of the app, as in the real app.
const WITH_LAN = new Set(['files', 'markdown', 'cut']);

export const fakeChats = () => ({
  sessions: Object.entries(CHATS).map(([id, [title]]) => ({ id, title, bot: WITH_LAN.has(id) ? 'lan' : 'assistant', updated_at: at })),
  messages: Object.fromEntries(Object.entries(CHATS).map(([id, [, messages]]) => [id, messages])),
});

export function chatCalls(state) {
  const { chats } = state;
  const last = (id) => chats.messages[id].at(-1);
  return {
    'ChatService.ListSessions': () => chats.sessions,
    'ChatService.GetMessages': (id) => chats.messages[id],
    'ChatService.GetPicture': () => PICTURE,
    'VoiceService.Prepare': () => true,
    'VoiceService.Hear': () => 'Nhắc anh Hùng gửi báo giá trước thứ sáu.',
    'ChatService.PickFile': () => {
      const name = state.attachments.shift();
      return name ? { token: `token-${name}`, ...file(name) } : null; // null: the person cancelled
    },
    'ChatService.TakeFile': (name) => ({ token: `token-${name}`, ...file(name) }),
    'ChatService.SendMessage': (id, bot, text, _think, web, tokens) => {
      const files = tokens.map((token) => file(token.replace('token-', '')));
      const session = id || 'new';
      if (!id) chats.sessions = [{ id: session, title: text, bot, updated_at: new Date().toISOString() }, ...chats.sessions];
      const before = chats.messages[session] ?? [];
      state.web.chats[session] = { on: web, sites: state.web.chats[session]?.sites ?? [] };
      const now = new Date().toISOString();
      chats.messages[session] = [...before, { ...ask(before.length + 1, text, files), created_at: now }, reply(before.length + 2, { state: 'writing', created_at: now })];
      return { session, seq: before.length + 2 };
    },
    'ChatService.RetryAnswer': (id) => {
      const { seq } = last(id);
      chats.messages[id] = [...chats.messages[id].slice(0, -1), reply(seq, { state: 'writing' })];
      return { session: id, seq };
    },
    'ChatService.ContinueAnswer': (id) => {
      Object.assign(last(id), { state: 'writing' });
      return { session: id, seq: last(id).seq };
    },
    'ChatService.SaveAnswer': (name, kind) => `${name}.${kind}`,
    'ChatService.StopAnswer': (id) => {
      if (chats.messages[id]) Object.assign(last(id), { state: 'stopped', text: 'Đã viết tới đây' });
      return true;
    },
    // As in Go: the step goes on only after the answer to this call.
    'ChatService.AnswerStep': (...said) => (state.said.push(said), true),
    'ChatService.OpenPath': (path) => (state.opened.push(path), true),
    'ChatService.RenameSession': (id, title) => ((chats.sessions.find((one) => one.id === id).title = title.trim()), true),
    'ChatService.DeleteSession': (id) => ((chats.sessions = chats.sessions.filter((one) => one.id !== id)), true),
  };
}

export const sendEvent = (page, name, data) => page.evaluate(([event, body]) => window._wails.dispatchWailsEvent({ name: event, data: body }), [name, said(data)]);
