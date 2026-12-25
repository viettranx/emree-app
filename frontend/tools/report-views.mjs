// The states of the reports for check-screens.mjs: name, what differs on the Go side, how to get there.
import { sendEvent } from './fake-chats.mjs';
import { modelsView } from './fake-models.mjs';
import { draft, fakeReports, GUESSED, LACKS, LAST_LACKS, MINE, ODD, ODD_NAMES, opened, PROPOSAL, TWO_SUMS } from './fake-reports.mjs';

const models = modelsView({ machine: 'rtx5070', usable: 11 * 1024 ** 3, best: ['gemma-4-e2b-q4', 'whisper-large-v3-q8'], changes: { 'gemma-4-e2b-q4': { installed: true, used_for: ['chat'] } } });
const reports = (more) => ({ os: 'windows', models, reports: more });
const button = (page, name) => page.getByRole('main').getByRole('button', { name, exact: typeof name === 'string' });

const open = async (page) => {
  await page.getByRole('button', { name: 'Báo cáo', exact: true }).click();
  await page.getByRole('heading', { level: 1, name: 'Báo cáo' }).waitFor();
};
const mine = async (page) => {
  await open(page);
  await page.getByRole('radio', { name: 'Của tôi' }).click();
};
const more = (name) => async (page) => page.getByRole('button', { name: `Thêm lựa chọn cho ${name}` }).click();
const use = async (page) => {
  await open(page);
  await button(page, 'Dùng mẫu Kết quả kinh doanh').click();
};
const picked = async (page) => {
  await use(page);
  await button(page, 'Chọn tệp').click();
  await page.getByText(/dòng$/).first().waitFor();
};
const framed = async (page) => page.frameLocator('iframe').getByRole('heading', { level: 1 }).waitFor();
const see = async (page) => {
  await picked(page);
  await button(page, 'Tạo báo cáo').click();
  await framed(page);
};
const filter = (name) => (page) => page.getByRole('group', { name: 'Phần đang xem' }).getByRole('button', { name }).click();
const alone = async (page) => {
  await see(page);
  await page.frameLocator('iframe').getByRole('button', { name: 'Phạm Thu Trang' }).first().click();
  await page.getByText('Chỉ xem “Phạm Thu Trang”').waitFor();
};
const rewrite = async (page) => {
  await alone(page);
  await page.getByRole('button', { name: /^Nhận xét đang ẩn/ }).click();
  await page.getByText('Đang viết nhận xét').waitFor();
};
const days = async (page) => {
  await see(page);
  await filter(/^Kỳ báo cáo/)(page);
  await page.getByRole('menuitem', { name: /^Từ ngày/ }).click();
};
const type = async (page, from, to) => {
  await page.getByRole('textbox', { name: 'Từ ngày' }).fill(from);
  await page.getByRole('textbox', { name: 'Đến ngày' }).fill(to);
};
const edit = async (page) => {
  await mine(page);
  await button(page, 'Sửa mẫu Báo cáo tuần cho chị Hà').click();
  await framed(page);
};
/** The controls lie beside the page, or behind a tab in a small window. */
const controls = async (page) => {
  const tab = page.getByRole('tab', { name: 'Chỉnh phần này' });
  if (await tab.count()) await tab.click();
};
const choose = async (page, name) => {
  await edit(page);
  await page.getByRole('button', { name, exact: true }).click();
};
const ask = async (page) => {
  await edit(page);
  await controls(page);
  await page.getByRole('textbox', { name: 'Nhờ trợ lý sửa' }).fill('đổi biểu đồ này thành cột theo tháng');
  await page.getByRole('button', { name: 'Gửi' }).click();
};
const told = (state) => (page) => sendEvent(page, 'report.assistant', { draft: 'd1', text: '', code: '', ...state });

export const REPORT_VIEWS = [
  ['start-papers-windows', { os: 'windows' }, (page) => page.getByRole('button', { name: /Soát lỗi/ }).last().scrollIntoViewIfNeeded()],
  ['start-proofread', reports(), async (page) => { await page.getByRole('button', { name: /Soát/ }).first().click(); await page.getByText('Soát lỗi chính tả và dấu câu', { exact: false }).waitFor(); }],
  ['start-scan', {}, async (page) => { await page.getByRole('button', { name: /bản scan thành bảng/ }).click(); await page.getByRole('heading', { level: 1 }).waitFor(); }],
  ['report-library', reports(), open],
  ['report-library-failed', { ...reports(), refuse: { 'ReportsService.Templates': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, open],
  ['report-library-menu', reports(), async (page) => { await open(page); await more('Kết quả kinh doanh')(page); }],
  ['report-library-end', reports(), async (page) => { await open(page); await page.getByRole('heading', { name: 'Bảng bất kỳ' }).scrollIntoViewIfNeeded(); }],
  ['report-mine', reports(), mine],
  ['report-mine-none', reports({ library: { ...fakeReports().library, mine: [] } }), mine],
  ['report-mine-menu', reports(), async (page) => { await mine(page); await more(MINE[0].name)(page); }],
  ['report-mine-new', reports(), async (page) => { await mine(page); await more(MINE[0].name)(page); await page.getByRole('menuitem', { name: 'Lấy bản mới' }).click(); }],
  ['report-mine-delete', reports(), async (page) => { await mine(page); await more(MINE[1].name)(page); await page.getByRole('menuitem', { name: 'Xoá' }).click(); }],
  ['report-mine-rename', reports(), async (page) => { await mine(page); await more(MINE[1].name)(page); await page.getByRole('menuitem', { name: 'Đổi tên' }).click(); }],
  ['report-file', reports(), use],
  ['report-file-dropped', reports(), async (page) => { await use(page); await sendEvent(page, 'file.dropped', { part: 'report', files: [{ token: 'x', name: 'Bán hàng 2026.xlsx' }] }); await page.getByText('Đã nhận ra đủ cột').waitFor(); }],
  ['report-file-over', reports(), async (page) => { await use(page); await page.locator('[data-file-drop-target]').evaluate((zone) => zone.classList.add('file-drop-target-active')); }],
  ['report-file-reading', { ...reports(), never: ['ReportsService.Pick'] }, async (page) => { await use(page); await button(page, 'Chọn tệp').click(); }],
  ['report-columns', reports(), picked],
  ['report-columns-open', reports(), async (page) => { await picked(page); await button(page, 'Xem các cột app đã chọn').click(); }],
  ['report-columns-pick', reports(), async (page) => { await picked(page); await button(page, 'Xem các cột app đã chọn').click(); await button(page, /^Sản phẩm: /).click(); }],
  ['report-columns-two', reports({ picked: TWO_SUMS }), picked],
  ['report-columns-more', reports(), async (page) => { await picked(page); await sendEvent(page, 'file.dropped', { part: 'report', files: [{ token: 'y', name: 'Bán hàng 2025.xlsx' }] }); await button(page, 'Bỏ bảng này').waitFor(); }],
  ['report-columns-more-lacks', reports({ picked: opened({ tables: LAST_LACKS }) }), picked],
  ['report-columns-missing', reports({ picked: LACKS }), picked],
  ['report-columns-guessing', { ...reports({ picked: ODD_NAMES }), never: ['ReportsService.Guess'] }, picked],
  ['report-columns-guessed', reports({ picked: ODD_NAMES, guessed: GUESSED }), async (page) => { await picked(page); await button(page, 'Đúng rồi, dùng các cột này').waitFor(); }],
  ['report-columns-guessed-partly', reports({ picked: ODD_NAMES, guessed: GUESSED.slice(1) }), async (page) => { await picked(page); await button(page, 'Đúng rồi, dùng các cột này').waitFor(); }],
  ['report-columns-guess-offer', reports({ picked: opened({ unknown: ODD, roles: opened().roles.map((one, i) => (i > 3 ? { ...one, column: '', sample: '' } : one)) }) }), picked],
  ['report-columns-switched', reports({ picked: LACKS }), async (page) => { await picked(page); await button(page, 'Dùng mẫu này').first().click(); await page.getByRole('heading', { level: 1, name: 'Tồn kho' }).waitFor(); }],
  ['report-page', reports(), see],
  ['report-page-export', reports(), async (page) => { await see(page); await button(page, 'Xuất').click(); await page.getByRole('menuitem', { name: /HTML/ }).waitFor(); }],
  ['report-page-exported', reports(), async (page) => { await see(page); await button(page, 'Xuất').click(); await page.getByRole('menuitem', { name: /PDF/ }).click(); await page.getByText('Đã lưu báo cáo vào Báo cáo kết quả kinh doanh.pdf').waitFor(); }],
  ['report-page-failed', { ...reports(), refuse: { 'ReportsService.View': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, async (page) => { await picked(page); await button(page, 'Tạo báo cáo').click(); await page.getByRole('alert').waitFor(); }],
  ['report-page-sample', reports(), async (page) => { await use(page); await button(page, 'Xem thử').click(); await framed(page); }],
  ['report-page-large', reports({ large: true, picked: opened({ rows: 186_000 }) }), async (page) => { await see(page); await page.getByRole('img', { name: /nặng/ }).hover(); }],
  ['report-page-period', reports(), async (page) => { await see(page); await filter(/^Kỳ báo cáo/)(page); }],
  ['report-page-compare', reports(), async (page) => { await see(page); await filter(/^So với/)(page); }],
  ['report-page-values', reports(), async (page) => { await see(page); await filter(/^Nhân viên/)(page); await page.getByRole('checkbox', { name: 'Lê Hoàng Anh' }).click(); }],
  ['report-page-notes', reports(), async (page) => { await see(page); await page.getByRole('button', { name: /lưu ý về số liệu/ }).click(); }],
  ['report-page-only', reports(), alone],
  ['report-page-writing', reports(), rewrite],
  ['report-page-remark-failed', reports(), async (page) => { await rewrite(page); await sendEvent(page, 'report.remark', { session: 's1', state: 'failed', code: 'no_memory' }); await page.getByRole('img', { name: /không đủ bộ nhớ/ }).hover(); }],
  ['report-page-days', reports(), days],
  ['report-page-days-turned', reports(), async (page) => { await days(page); await type(page, '31/1/2025', '1/1/2025'); }],
  ['report-page-no-rows', reports(), async (page) => { await days(page); await type(page, '1/1/2025', '31/1/2025'); await page.getByRole('button', { name: 'Xem', exact: true }).click(); await page.getByRole('heading', { name: 'Phần này không có số liệu' }).waitFor(); }],
  ['report-edit', reports(), edit],
  ['report-edit-share', reports(), async (page) => { await choose(page, 'Tỷ trọng theo kênh'); await controls(page); }],
  ['report-edit-table', reports(), async (page) => { await choose(page, 'Khách hàng mua nhiều nhất'); await controls(page); }],
  ['report-edit-remark', reports(), async (page) => { await choose(page, 'Nhận xét'); await controls(page); }],
  ['report-edit-hidden', reports(), async (page) => { await edit(page); await button(page, /ẩn “Tỷ trọng theo kênh”/).click(); await button(page, /hiện “Tỷ trọng theo kênh”/).waitFor(); }],
  ['report-edit-rename', reports(), async (page) => { await choose(page, 'Khách hàng mua nhiều nhất'); await page.getByRole('button', { name: 'Khách hàng mua nhiều nhất', exact: true }).click(); }],
  ['report-edit-asking', reports(), ask],
  ['report-edit-ask-failed', reports(), async (page) => { await ask(page); await told({ state: 'failed', code: 'no_model' })(page); await page.getByRole('alert').waitFor(); }],
  ['report-edit-proposal', reports(), async (page) => { await ask(page); await told({ state: 'done', text: PROPOSAL.text })(page); await page.getByRole('button', { name: 'Giữ', exact: true }).waitFor(); }],
  ['report-edit-leave', reports({ draft: draft({ changed: true, canUndo: true }) }), async (page) => { await edit(page); await page.getByRole('button', { name: 'Trò chuyện', exact: true }).click(); await page.getByRole('dialog').waitFor(); }],
];
