// Templates, one open file and its report for the fake Go side. The page is a finished report with invented numbers.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const SAMPLE = readFileSync(join(import.meta.dirname, 'sample-report.html'), 'utf8');
const BRANCHES = ['Quận 1', 'Quận 7', 'Gò Vấp', 'Thủ Đức', 'Tân Bình'];
const LONG = 'Doanh thu theo nhóm khách hàng thân thiết của từng chi nhánh';

const card = (id, area, icon, name, about, needs, wants = [], more = {}) => ({ id, name, about, icon, area, needs, wants, source: 'builtin', base: '', baseName: '', baseChanged: false, news: [], ...more });
const SALES = card('kinh-doanh', 'sales', 'chart-column', 'Kết quả kinh doanh', 'Bán được bao nhiêu, lãi bao nhiêu, ai và nơi nào bán tốt.', ['Ngày', 'Thành tiền'], ['Kênh', 'Chi nhánh', 'Nhân viên', 'Sản phẩm', 'Giá vốn']);
const STOCK = card('ton-kho', 'stock', 'warehouse', 'Tồn kho', 'Mặt hàng nào sắp hết, mặt hàng nào tồn lâu, tổng giá trị hàng.', ['Tên hàng', 'Số lượng tồn']);
const ANY = card('bang-bat-ky', 'stock', 'table-2', 'Bảng bất kỳ', 'Đưa bảng nào cũng được, app tự chọn biểu đồ hợp với số liệu.', ['Một bảng có dòng tiêu đề']);
const AREAS = [
  { id: 'sales', name: 'Bán hàng', templates: [SALES, card('san-pham', 'sales', 'package', 'Sản phẩm bán chạy', 'Mặt hàng nào mang về phần lớn doanh thu, mặt hàng nào bán chậm.', ['Tên hàng', 'Thành tiền']), card('khach-hang', 'sales', 'users', 'Khách hàng', 'Ai mua nhiều nhất, bao nhiêu khách mới, ai lâu chưa quay lại.', ['Tên khách', 'Thành tiền'])] },
  { id: 'money', name: 'Tiền', templates: [card('cong-no', 'money', 'receipt', 'Công nợ', 'Ai đang nợ, nợ bao lâu, tuần này phải trả ai.', ['Tên khách', 'Số tiền còn nợ']), card('tai-chinh', 'money', 'banknote', 'Thu chi và lãi lỗ', 'Tiền vào, tiền ra theo từng khoản và số còn lại.', ['Ngày', 'Thu hoặc Chi']), card('ngan-sach', 'money', 'scale', 'Ngân sách và thực tế', 'Khoản nào đã vượt dự tính, khoản nào còn dư.', ['Khoản mục', 'Ngân sách', 'Đã chi'])] },
  { id: 'people', name: 'Con người và công việc', templates: [card('cong-viec', 'people', 'list-checks', 'Tiến độ công việc', 'Việc nào xong, việc nào trễ, ai đang giữ nhiều việc.', ['Tên việc']), card('cham-cong-luong', 'people', 'calendar-days', 'Chấm công và quỹ lương', 'Ngày công, đi muộn, nghỉ phép và tổng lương từng phòng.', ['Họ tên', 'Ngày']), card('bien-ban-hop', 'people', 'notebook-pen', 'Biên bản họp', 'Vấn đề, quyết định và việc cần làm của từng người.', ['Bản ghi cuộc họp'])] },
  { id: 'stock', name: 'Kho, quảng cáo và bảng khác', templates: [STOCK, card('quang-cao', 'stock', 'megaphone', 'Hiệu quả quảng cáo', 'Đã chi bao nhiêu, mỗi đơn tốn bao nhiêu, chiến dịch nào nên dừng.', ['Chiến dịch', 'Số tiền đã chi']), ANY] },
];
const own = (id, base, name, about, more = {}) => ({ ...AREAS.flatMap(({ templates }) => templates).find((one) => one.id === base), id, name, about, source: 'mine', base, baseName: AREAS.flatMap(({ templates }) => templates).find((one) => one.id === base).name, ...more });
export const MINE = [
  own('m1', 'kinh-doanh', 'Báo cáo tuần cho chị Hà', 'Bỏ phần kế hoạch, thêm doanh thu theo nhóm hàng.', { baseChanged: true, news: ['Biểu đồ từ tiền hàng đến lãi gộp', 'Nhóm A, B, C trong bảng sản phẩm'] }),
  own('m2', 'quang-cao', 'Quảng cáo Tết', 'Chỉ xem Facebook và TikTok, mỗi ngày một cột.'),
  own('m3', 'cong-no', 'Theo dõi khách nợ quá hạn của ba chi nhánh phía Nam', 'Chỉ giữ khách nợ trên 30 ngày.', { source: 'imported' }),
];

const COLUMNS = [['Mã hoá đơn', 'HD10412'], ['Thời gian', '24/12/2026'], ['Tổng tiền hàng', '1.890.000'], ['Khách cần trả', '1.795.500'], ['Tên hàng', 'Bếp từ đôi'], ['Kênh bán', 'Website'], ['Chi nhánh', 'Gò Vấp'], ['Người bán', 'Lý Thu Thảo'], ['Giá vốn', '1.285.000']].map(([name, one]) => ({ name, samples: [one, '', ''] }));
const role = (id, name, column, sample, needed = false) => ({ id, name, needed, column, sample });
const ROLES = [role('day', 'Ngày', 'Thời gian', '24/12/2026', true), role('amount', 'Doanh thu', 'Khách cần trả', '1.795.500', true), role('product', 'Sản phẩm', 'Tên hàng', 'Bếp từ đôi'), role('channel', 'Kênh', 'Kênh bán', 'Website'), role('branch', 'Chi nhánh', 'Chi nhánh', 'Gò Vấp'), role('staff', 'Nhân viên', 'Người bán', 'Lý Thu Thảo'), role('cost', 'Giá vốn', 'Giá vốn', '1.285.000'), role('target', 'Kế hoạch', '', '')];
const sums = (...values) => ['HD10412', 'HD10413', 'HD10414'].map((label, i) => ({ label, value: `${values[i]} đ` }));
const ASK = [{ role: 'amount', name: 'Doanh thu', choices: [{ column: 'Khách cần trả', hint: 'Có vẻ đã trừ giảm giá, nên chọn', best: true, samples: sums('1.795.500', '650.000', '4.185.000') }, { column: 'Tổng tiền hàng', hint: 'Có vẻ chưa trừ giảm giá', best: false, samples: sums('1.890.000', '650.000', '4.650.000') }] }];
const table = (id, name, about, more = {}) => ({ id, name, about, optional: true, filled: false, added: false, file: '', sheet: '', rows: 0, from: '', to: '', columns: [], roles: [], ask: [], missing: [], unknown: [], ready: false, ...more });
const MAIN = table('sales', 'Bảng bán hàng', 'Mỗi dòng là một đơn hoặc một lần bán', { optional: false, filled: true, ready: true });
const LAST = ['previous', 'Bảng bán hàng kỳ trước', 'Có các cột giống bảng bán hàng'];
const filled = { filled: true, added: true, file: 'Bán hàng 2025.xlsx', rows: 5210, from: '2024-12-01', to: '2025-11-30', columns: COLUMNS, roles: ROLES.slice(0, 5), ready: true };
export const WITH_LAST = [MAIN, table(...LAST, filled)];
export const LAST_LACKS = [MAIN, table(...LAST, { ...filled, file: 'So_ban_hang_nam_ngoai_ban_cuoi_cung_da_sua_lan_3.xlsx', sheet: 'Tổng hợp', missing: [{ id: 'amount', name: 'Doanh thu' }], ready: false })];
export const opened = (more = {}) => ({ session: 's1', template: SALES, file: 'Bán hàng 2026.xlsx', rows: 6532, from: '2025-12-01', to: '2026-12-24', sample: false, tables: [MAIN, table(...LAST)], columns: COLUMNS, roles: ROLES, ask: [], missing: [], instead: [], ready: true, ...more });
/** What Go says about the whole file is the same for its first table. */
export const withMain = ({ tables, ...all }) => ({ ...all, tables: tables.map((one, i) => ({ ...one, said: {}, ...(i === 0 && { filled: true, file: all.file, rows: all.rows, from: all.from, to: all.to, columns: all.columns, roles: all.roles, ask: all.ask, missing: all.missing, unknown: all.unknown ?? [], ready: all.ready }) })) });
export const TWO_SUMS = opened({ ask: ASK, ready: false });
export const LACKS = opened({
  file: 'Danh sách kho.xlsx', rows: 486, from: '', to: '', ready: false, roles: ROLES.map((one) => ({ ...one, column: '', sample: '' })), missing: [{ id: 'amount', name: 'Thành tiền' }],
  columns: ['Mã hàng', 'Tên hàng', 'Kho', 'Số lượng tồn', 'Giá vốn', 'Mức thấp nhất'].map((name) => ({ name, samples: ['', '', ''] })),
  instead: [{ template: STOCK, fits: true, has: ['Tên hàng', 'Số lượng tồn'] }, { template: ANY, fits: false, has: [] }],
});

export const ODD = ['Bán hôm nào', 'Đơn số mấy', 'Ai mua', 'Mua gì', 'Thu về', 'Ai bán cho khách hôm đó'];
const SAID = ['24/12/2026', 'DH0412', 'Chị Lan', 'Bếp từ đôi', '1.795.500', 'Lý Thu Thảo'];
export const ODD_NAMES = opened({
  file: 'So ban hang.xlsx', rows: 214, from: '', to: '', ready: false, unknown: ODD, columns: ODD.map((name, i) => ({ name, samples: [SAID[i], '', ''] })),
  roles: ROLES.map((one) => ({ ...one, column: '', sample: '' })), missing: [{ id: 'day', name: 'Ngày' }, { id: 'amount', name: 'Doanh thu' }], instead: [{ template: ANY, fits: false, has: [] }],
});
export const GUESSED = [['amount', 'Doanh thu', 4], ['day', 'Ngày', 0], ['product', 'Sản phẩm', 3], ['staff', 'Nhân viên', 5]].map(([role, name, i]) => ({ role, name, column: ODD[i], samples: [SAID[i]] }));

const PERIODS = [['latest', 'Tháng mới nhất', '01/12 – 24/12/2026'], ['this_week', 'Tuần này', '21/12 – 24/12/2026'], ['last_month', 'Tháng trước', '01/11 – 30/11/2026'], ['this_quarter', 'Quý này', '01/10 – 24/12/2026'], ['this_year', 'Năm nay', '01/01 – 24/12/2026'], ['all', 'Toàn bộ', '01/12/2025 – 24/12/2026']].map(([id, name, range]) => ({ id, name, range }));
const COMPARES = [['before', 'Kỳ liền trước', '01/11 – 24/11', false], ['year', 'Cùng kỳ năm trước', '', true], ['none', 'Không so', '', false]].map(([id, name, range, none]) => ({ id, name, range, none }));
const DIMENSIONS = [{ role: 'branch', name: 'Chi nhánh', values: BRANCHES }, { role: 'channel', name: 'Kênh', values: ['Cửa hàng', 'Website', 'Zalo', 'Shopee'] }, { role: 'staff', name: 'Nhân viên', values: ['Nguyễn Thị Mai', 'Phạm Thu Trang', 'Lê Hoàng Anh', 'Đỗ Minh Quân', 'Lê Ngọc Yến', 'Nguyễn Thị Phương Linh', 'Đỗ Quốc Huy', 'Võ Hải Đăng', 'Hồ Bảo Trân', 'Bùi Đức Anh', 'Mai Thanh Tùng', 'Đinh Khánh Vy', 'Tạ Hoàng Nam', 'Lâm Mỹ Duyên', 'Cao Văn Phúc'] }];
const NOTES = [{ text: 'Không tính 12 đơn đã huỷ và 5 đơn trả hàng (8.400.000 đ).', tone: 'warn' }, { text: 'Tháng 12 mới có đến ngày 24, nên so với từ ngày 1 đến ngày 24 tháng 11.', tone: 'neutral' }, { text: 'Doanh thu lấy theo cột “Khách cần trả”, đã trừ giảm giá.', tone: 'neutral' }];

const block = (id, kind, icon, title, more = {}) => ({ id, kind, title, icon, hidden: false, missing: '', form: '', forms: [], metric: '', by: '', grain: '', top: 0, split: '', figures: [], half: false, ...more });
const chart = (id, title, more) => block(id, 'chart', 'chart-column', title, { metric: 'sales.revenue', forms: ['column', 'line'], form: 'column', ...more });
const BLOCKS = [
  block('b0', 'figures', 'hash', 'Các con số chính'), block('b1', 'text', 'sticky-note', 'Nhận xét'), chart('b2', 'Doanh thu theo thời gian', { by: 'day', grain: 'week', forms: ['auto', 'column', 'stack', 'line', 'calendar'], form: 'line' }),
  chart('b3', 'Doanh thu theo nhân viên', { by: 'staff', top: 8, half: true, forms: ['bar'], form: 'bar' }), chart('b4', 'Tỷ trọng theo kênh', { by: 'channel', half: true, forms: ['auto', 'bar', 'share', 'donut', 'tree'], form: 'share', kind: 'share' }),
  chart('b5', 'So với kế hoạch theo nhân viên', { by: 'staff', top: 8, forms: ['progress'], form: 'progress' }), block('b8', 'table', 'table-2', 'Khách hàng mua nhiều nhất', { metric: 'sales.revenue', by: 'customer', top: 10 }), block('b9', 'rows', 'list', 'Giao dịch lớn nhất'),
  chart('b20', LONG, { missing: 'Nhóm khách' }),
];
export const draft = (more = {}) => ({
  id: 'd1', template: MINE[0], changed: false, blocks: BLOCKS, metrics: [['sales.revenue', 'Doanh thu'], ['sales.orders', 'Số đơn'], ['sales.aov', 'Trung bình mỗi đơn'], ['sales.profit', 'Lãi gộp']].map(([id, name]) => ({ id, name, area: 'sales' })),
  roles: [['day', 'Thời gian'], ['product', 'Sản phẩm'], ['channel', 'Kênh'], ['branch', 'Chi nhánh'], ['staff', 'Nhân viên'], ['customer', 'Khách hàng']].map(([id, name]) => ({ id, name })), period: 'latest_month', grains: ['auto', 'day', 'week', 'month', 'quarter', 'year'], tops: [5, 8, 10, 15, 20], accent: '', accents: [], filters: [], switch: '', proposal: null, canUndo: false, ...more,
});
export const PROPOSAL = { text: 'Mình đổi biểu đồ này sang cột và gom theo tháng.', changes: ['«Doanh thu theo thời gian»: đổi dạng thành cột', '«Doanh thu theo thời gian»: chia theo thời gian: tháng'] };

/** The sample with what the app adds: parts that can be chosen and values that can be looked at alone. */
function page({ remark, marks, sample = SAMPLE }) {
  let at = 0;
  let html = sample.replace(/<section class="block/g, () => `<section data-b="b${at++}" class="block`);
  if (marks) html = html.replace(/<span class="n">([^<]+)<\/span>/g, '<span class="n"><a data-only="staff:$1">$1</a></span>');
  return remark ? html : html.replace(/<section data-b="b\d+" class="block card full"><h2>Nhận xét<\/h2>.*?<\/section>/s, '');
}

/** Made anew for every page, since the calls change it. */
export const fakeReports = (more = {}) => structuredClone({ library: { areas: AREAS, mine: MINE }, picked: opened(), imported: MINE[2], saved: 'Báo cáo kết quả kinh doanh.html', remark: true, large: false, draft: draft(), queries: [], changes: [], ...more });

export function reportCalls(state) {
  const { reports } = state;
  const edited = (change) => (reports.draft = { ...reports.draft, changed: true, canUndo: true, ...change });
  const mine = (id) => reports.library.mine.find((one) => one.id === id);
  return {
    'ReportsService.Templates': () => reports.library,
    'ReportsService.Copy': (id) => { const made = own('m9', id, `${SALES.name} (bản sao)`, SALES.about); reports.library = { ...reports.library, mine: [made, ...reports.library.mine] }; return made; },
    'ReportsService.Rename': (id, name) => Object.assign(mine(id), { name }),
    'ReportsService.Restore': (id) => Object.assign(mine(id), { baseChanged: false }),
    'ReportsService.Delete': (id) => { reports.library = { ...reports.library, mine: reports.library.mine.filter((one) => one.id !== id) }; return true; },
    'ReportsService.Export': () => 'Kết quả kinh doanh.json',
    'ReportsService.Import': () => reports.imported,
    'ReportsService.Pick': () => (reports.picked = withMain(reports.picked)),
    'ReportsService.Take': () => (reports.picked = withMain(reports.picked)),
    'ReportsService.Sample': () => (reports.picked = opened({ sample: true, file: '' })),
    'ReportsService.Assign': (_session, _table, said) => (reports.picked = withMain({ ...reports.picked, ask: [], missing: [], instead: [], roles: ROLES.map((one) => (said[one.id] ? { ...one, column: said[one.id] } : one)), ready: true })),
    'ReportsService.Guess': () => reports.guessed ?? [],
    'ReportsService.PickMore': () => (reports.picked = { ...reports.picked, tables: WITH_LAST }),
    'ReportsService.TakeMore': () => (reports.picked = { ...reports.picked, tables: WITH_LAST }),
    'ReportsService.DropMore': () => (reports.picked = { ...reports.picked, tables: opened().tables }),
    'ReportsService.View': (_session, query) => {
      reports.queries.push(query);
      const own = query.period === 'custom';
      const empty = own && query.to < '2025-12-01' ? { from: query.from, to: query.to, first: '2025-12-01', last: '2026-12-24', nearest: [{ name: 'Tháng 12/2026', from: '2026-12-01', to: '2026-12-24' }, { name: 'Tháng 12/2025', from: '2025-12-01', to: '2025-12-31' }] } : null;
      const remark = reports.remark && reports.queries.length === 1 || reports.written === JSON.stringify({ ...query, dark: false });
      return { html: page({ remark, marks: !query.draft, sample: reports.sample }), title: 'Báo cáo kết quả kinh doanh', file: reports.picked.file, periods: PERIODS, period: query.period || 'latest', compares: COMPARES, compare: query.compare || 'before', dimensions: DIMENSIONS, notes: NOTES, remark: remark ? 'ready' : 'none', empty, size: reports.large ? 2_400_000 : 61_000, large: reports.large, ...reports.view };
    },
    'ReportsService.WriteRemark': (_session, query) => ((reports.written = JSON.stringify({ ...query, dark: false })), true),
    'ReportsService.StopRemark': () => ((reports.written = ''), true),
    'ReportsService.Save': () => reports.saved,
    'ReportsService.Print': () => 'Báo cáo kết quả kinh doanh.pdf',
    'ReportsService.Close': () => true,
    'ReportsService.Draft': () => reports.draft,
    'ReportsService.Change': (_draft, change) => {
      reports.changes.push(change);
      const blocks = [...reports.draft.blocks];
      const at = blocks.findIndex(({ id }) => id === change.block);
      if (change.op === 'move') blocks.splice(change.to, 0, ...blocks.splice(at, 1));
      else if (change.op === 'add') blocks.splice(at + 1, 0, chart('b21', 'Doanh thu theo chi nhánh', { by: 'branch', top: 5, forms: ['bar', 'share', 'donut'], form: 'bar' }));
      else if (change.op === 'hide' || change.op === 'show') blocks[at] = { ...blocks[at], hidden: change.op === 'hide' };
      else blocks[at] = { ...blocks[at], [change.op]: change.op === 'top' ? Number(change.value) : change.op === 'half' ? change.value === 'true' : change.value };
      return edited({ blocks });
    },
    'ReportsService.Undo': () => (reports.draft = draft()),
    'ReportsService.KeepDraft': () => ((reports.draft = { ...reports.draft, changed: false, canUndo: false }), reports.draft.template),
    'ReportsService.DropDraft': () => true,
    'ReportsService.Ask': () => ((reports.draft = { ...reports.draft, proposal: PROPOSAL }), true),
    'ReportsService.Current': () => reports.draft,
    'ReportsService.Switch': (_session, template) => (reports.picked = opened({ file: reports.picked.file, rows: reports.picked.rows, template: AREAS.flatMap(({ templates }) => templates).find(({ id }) => id === template), from: '', to: '' })),
    'ReportsService.StopAsk': () => true,
    'ReportsService.Accept': (_draft, keep) => edited({ proposal: null, ...(keep ? {} : { changed: false, canUndo: false }) }),
  };
}
