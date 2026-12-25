// Invented data for the pictures to share: a small furniture company on a PC with an RTX 5070. No real person or company.
import { BOTS, TEMPLATES } from './fake-bots.mjs';
import { step } from './fake-steps.mjs';
import { modelsView } from './fake-models.mjs';

export const GEMMA = 'gemma-4-12b-q4';
const WHISPER = 'whisper-large-v3-q8';
const best = [GEMMA, WHISPER];
const card = { machine: 'rtx5070', usable: 11 * 1024 ** 3, best };
export const fresh = () => ({ os: 'windows', settings: { 'app.welcomed': false }, models: modelsView(card) });
export const installed = (changes = {}) => modelsView({
  ...card,
  changes: { [GEMMA]: { installed: true, used_for: ['chat', 'translate'] }, [WHISPER]: { installed: true, used_for: ['speech'] }, ...changes },
});
export const downloading = () => installed({
  'gemma-4-e4b-q4': { download: { id: 'gemma-4-e4b-q4', bytes_done: 3_720_000_000, bytes_total: 6_100_000_000, speed: 48_600_000, state: 'running' } },
});

const today = (time) => `2026-12-24T${time}:00+07:00`;
const file = (name) => ({ name, path: `C:\\Users\\Ngoc\\Documents\\${name}`, size: 48_200, is_picture: false });
const ask = (text, files = [], at = '09:14') => ({ seq: 1, role: 'user', state: 'done', text, thinking: '', code: '', model: '', files, seen_from: 1, created_at: today(at) });
const reply = (text, more = {}, at = '09:15') => ({ seq: 2, role: 'assistant', state: 'done', text, thinking: '', code: '', model: GEMMA, steps: null, seen_from: 1, tokens_in: 3184, tokens_out: 412, tokens_per_s: 46.8, created_at: today(at), ...more });

const QUOTES = `Mình đã so hai báo giá. **Minh Phát rẻ hơn 6.100.000 đ** cho cùng số lượng, nhưng giao chậm hơn 5 ngày.

| Hạng mục | An Khang | Minh Phát |
|---|--:|--:|
| 40 ghế văn phòng | 58.000.000 | 54.400.000 |
| 12 bàn họp nhỏ | 33.600.000 | 32.100.000 |
| Vận chuyển, lắp đặt | 4.500.000 | 3.500.000 |
| **Tổng cộng** | **96.100.000** | **90.000.000** |

**Nên hỏi lại trước khi chốt:**

- Minh Phát chưa ghi rõ thời gian bảo hành ghế
- An Khang giảm thêm 3% nếu đặt cọc trước ngày 28/12

Bạn có muốn mình soạn thư hỏi lại cả hai bên không?`;

const DUE = 'Hợp đồng/hop-dong-an-khang.docx';
const STEPS = [
  { ...step(1, 'list_folder', 'done', { path: 'Hợp đồng', total: 6, detail: 'hop-dong-an-khang.docx\nhop-dong-minh-phat.docx\nphu-luc-thanh-toan.docx\nbang-gia-2026.xlsx\nlich-giao-hang.md\nbien-ban-nghiem-thu.pdf' }), thinking: 'Cần xem trong thư mục có những hợp đồng nào.' },
  step(2, 'search_files', 'done', { query: 'thời hạn thanh toán', path: 'Hợp đồng', total: 2, detail: 'hop-dong-an-khang.docx, dòng 42: Bên B thanh toán trong 15 ngày\nhop-dong-minh-phat.docx, dòng 38: Thanh toán trong 30 ngày' }),
  step(3, 'read_file', 'done', { path: DUE, from: 30, to: 60, total: 128 }),
];
export const CHANGE = step(4, 'edit_file', 'waiting', {
  path: DUE, from: 42, to: 42, text: 'Hợp đồng An Khang đang ghi 15 ngày, khác với Minh Phát. Mình sửa điều khoản này thành 30 ngày nhé.',
  before: 'Bên B thanh toán trong 15 ngày kể từ ngày nhận hoá đơn.', after: 'Bên B thanh toán trong 30 ngày kể từ ngày nhận hoá đơn.',
});

const CHATS = [
  ['quotes', 'So hai báo giá ghế', 'assistant', [ask('So sánh [[file:1]] với [[file:2]] giúp mình, bên nào có lợi hơn?', [file('bao-gia-an-khang.xlsx'), file('bao-gia-minh-phat.docx')]), reply(QUOTES, { thinking: 'Hai tệp cùng có ba phần: ghế, bàn và vận chuyển.\nCần cộng lại từng bên rồi so tổng, sau đó xem điều kiện giao hàng và bảo hành.' })]],
  ['contract', 'Đổi hạn thanh toán', 'assistant', [ask('Xem các hợp đồng rồi sửa hạn thanh toán của An Khang thành 30 ngày giúp mình.', [], '10:02'), reply('', { state: 'writing', steps: STEPS }, '10:02')]],
  ['email', 'Thư gửi khách Singapore', 'lan'], ['post', 'Bài đăng Tết cho sofa Mây', 'content'], ['plan', 'Giao hàng cuối năm', 'assistant'],
  ['minutes', 'Tóm tắt họp thứ Hai', 'minutes'], ['holiday', 'Lịch nghỉ Tết', 'assistant'], ['reply', 'Khách hỏi bảo hành', 'support'],
  ['stock', 'Danh sách hàng sắp hết', 'assistant'], ['interview', 'Câu hỏi phỏng vấn', 'assistant'],
];
export const chats = () => ({
  sessions: CHATS.map(([id, title, bot], i) => ({ id, title, bot, updated_at: today(i < 2 ? '10:02' : '08:30') })),
  messages: Object.fromEntries(CHATS.map(([id, title, , messages]) => [id, structuredClone(messages ?? [ask(title), reply('Mình đã làm xong.')])])),
});

const like = (id, more) => {
  const { name, avatar, about, calls_self, calls_you, soul } = TEMPLATES.find((one) => one.id === id);
  return { id, name, avatar, about, calls_self, calls_you, soul, template: id, model: '', access: 'write', folders: [], ...more };
};
export const bots = () => [
  { ...BOTS[0], chats: 34 }, { ...BOTS[1], chats: 18 }, like('minutes', { name: 'Thư ký họp', chats: 11 }),
  ...TEMPLATES.filter(({ id }) => !['translator', 'minutes'].includes(id)).slice(0, 5).map(({ id }, i) => like(id, { chats: [9, 7, 5, 3, 2][i] })),
];

const day = (n) => `2026-12-${n}T09:14:00+07:00`;
const doc = (id, name, state, more) => ({ id, name, size: 1_240_000, source: 'en', target: 'vi', state, code: '', progress: 1, created_at: day(24), ...more });
export const DOCS = [
  doc('running', 'supplier-agreement-2027.docx', 'running', { progress: 0.62, size: 2_310_000 }),
  doc('queued', 'huong-dan-lap-rap.docx', 'queued', { source: 'vi', target: 'en', progress: 0, size: 860_000 }),
  doc('a', 'product-catalogue.docx', 'done', { created_at: day(23) }), doc('b', 'warranty-policy.docx', 'done', { created_at: day(22), size: 184_000 }),
];
export const DOC_DONE = [doc('done', 'supplier-agreement-2027.docx', 'done', { size: 2_310_000 }), ...DOCS.slice(2), doc('c', 'thu-moi-hop-tac.docx', 'done', { created_at: day(21), size: 42_000, source: 'vi', target: 'en' })];
const art = (id, kind, name) => ({ id, kind, path: `runs/done/output/${name}`, size: 2_340_000 });
export const DOC_RESULT = {
  source: 'en', target: 'vi', segments: 214, cached: 0, resumed: 0, kept: 0, plain: [], failed: [], notes: [], simple: false, saved: [],
  artifacts: [art('a1', 'translated', 'supplier-agreement-2027.vi.docx'), art('a2', 'bilingual', 'supplier-agreement-2027.en-vi.docx')],
};

const sound = (id, name, state, length_ms, more) => ({ id, name, state, code: '', language: 'vi', words: [], model: WHISPER, length_ms, done_ms: length_ms, created_at: Date.parse(day(24)), lines: 240, doubts: 0, ...more });
export const RECORDINGS = [
  sound('running', 'hop-ke-hoach-quy-1.mp4', 'running', 3_480_000, { done_ms: 2_157_000, lines: 310 }), sound('queued', 'phong-van-khach-hang.mp3', 'queued', 1_320_000, { done_ms: 0, lines: 0 }),
  sound('done', 'hop-giao-ban-thu-hai.m4a', 'done', 2_532_000, { created_at: Date.parse(day(21)), doubts: 1 }), sound('d2', 'goi-voi-nha-cung-cap.m4a', 'done', 912_000, { created_at: Date.parse(day(20)) }), sound('d3', 'dao-tao-nhan-vien-moi.mp4', 'done', 4_260_000, { created_at: Date.parse(day(18)) }),
];
const SAID = ['Chào mọi người, mình bắt đầu họp giao ban nhé.', 'Tuần rồi mình giao được chín mươi đơn, trễ ba đơn ở quận Gò Vấp vì xe hỏng giữa đường.', 'Kho phía Nam còn thiếu hai người. Chị Hoa báo thứ Năm có thêm người mới, nên từ tuần sau sẽ đủ ca.', 'Còn báo giá bốn mươi cái ghế cho khách bên quận Bảy thì sao anh Minh?', 'Em đang chờ giá vải, chiều nay có là em gửi luôn.', 'Khách này họ hỏi thêm bảo hành khung gỗ, em ghi rõ hai năm vào báo giá nhé.', 'Hai khách lớn hỏi mẫu sofa mới, mình nên chụp lại bộ ảnh trước Tết.', 'Vậy chốt thứ Sáu gửi báo giá, chị Hoa xếp lại ca, chị Trang lo bộ ảnh.', 'Tuần sau mình họp sớm hơn nửa tiếng để kịp kiểm kho cuối năm.'];
export const TEXT = SAID.map((text, i) => ({ seq: i + 1, start_ms: 12_000 + i * 263_000, end_ms: 20_000 + i * 263_000, text, doubt: '', edited: false }));

const set = (id, name, about, sources, updated_at) => ({ id, name, about, sources, created_at: day('02'), updated_at });
export const SETS = [
  set('kho', 'Vận hành kho', 'Giao hàng, nhân sự kho, kiểm kê', 4, day(24)), set('khach', 'Khách hàng lớn', 'Hợp đồng, thoả thuận, người liên hệ', 13, day(23)), set('sp', 'Sản phẩm và bảo hành', 'Thông số, chất liệu, cách bảo quản, đổi trả', 26, day(22)),
  set('ns', 'Nội quy và nhân sự', 'Giờ làm, nghỉ phép, lương thưởng', 9, day(20)), set('hop', 'Biên bản họp 2026', 'Biên bản giao ban và họp kế hoạch', 41, day(21)), set('ncc', 'Nhà cung cấp', 'Báo giá, hợp đồng, lịch giao vật tư', 17, day(18)),
];

const RUN_AT = day(21);
const LINES = TEXT.slice(0, 5).map(({ start_ms, end_ms, text }) => ({ start_ms, end_ms, text }));
const TASKS = [['Gửi báo giá 40 ghế cho khách quận 7', 'Minh', 'thứ Sáu'], ['Xếp lại ca cho kho phía Nam', 'Hoa', 'thứ Ba tuần sau'], ['Chụp bộ ảnh mới cho mẫu sofa', 'Trang', 'trước Tết'], ['Gọi xin lỗi ba khách bị giao trễ', 'Hùng', 'ngày mai'], ['Kiểm kho cuối năm', 'Hoa, Hùng', '30/12']];
const MINUTES = `Ngày họp: 21/12/2026

## Tóm tắt

Cuộc họp bàn việc giao hàng tuần qua, nhân sự kho phía Nam và báo giá cho khách mới. Tuần rồi giao được 90 đơn, trễ 3 đơn ở quận Gò Vấp vì xe hỏng.

## Vấn đề

- Kho phía Nam thiếu **hai người**, phải chia ca hết tuần này
- Báo giá 40 ghế còn chờ giá vải từ nhà cung cấp

## Quyết định

- Gửi báo giá vào thứ Sáu, ghi rõ bảo hành khung gỗ hai năm
- Chụp lại bộ ảnh sofa trước Tết

## Insight

- Hai khách lớn cùng hỏi mẫu sofa mới, nên ưu tiên mẫu này trong đợt Tết

## Việc cần làm
`;
const TASK_TABLE = { kind: 'table', data: { columns: ['Việc', 'Người làm', 'Hạn'], rows: TASKS } };
const SCRIPT = { kind: 'transcript', data: { lines: LINES } };
export const RAN = { created_at: RUN_AT, finished_at: '2026-12-21T09:23:40+07:00' };
export const OUTPUTS = { write: { t: SCRIPT }, fix: { o: SCRIPT }, form: { t: { kind: 'text', data: MINUTES } }, facts: { r: TASK_TABLE }, web: { result: { kind: 'file', data: { id: 'web', name: 'Biên bản họp giao ban.html', size: 64_000 } } } };

