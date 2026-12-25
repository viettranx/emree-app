// The states of the assistant beside the canvas for check-screens.mjs.
import { bills, broken, BROKE, CANNOT, english, englishHalfway, EXPLAINED, NO_PLACE, NO_WIRE, repair, shorter, tell, TOO_MUCH, WHICH } from './fake-assistant.mjs';
import { modelsView } from './fake-models.mjs';
import { MEETING, mine, RUNS, TO_TABLE } from './fake-workflows.mjs';

const MINE = 'Biên bản họp giao ban';
export const press = (page, name) => page.getByRole('button', { name, exact: typeof name === 'string' }).click();
export const say = async (page, state, text) => {
  const before = state.workflows.asked.length;
  await page.getByRole('textbox', { name: 'Nói điều bạn muốn đổi' }).fill(text);
  await page.keyboard.press('Enter');
  while (state.workflows.asked.length === before) await page.waitForTimeout(20);
  await page.waitForTimeout(60);
};
const settle = (page) => page.waitForTimeout(250);

/** `flows` and `edit` come from workflow-views.mjs. */
export function assistViews(flows, edit, open) {
  const talk = (text, answer, then) => async (page, state) => {
    await edit(MINE)(page);
    await press(page, 'Trợ lý quy trình');
    await say(page, state, text);
    if (answer) await tell(page, state, answer);
    await settle(page);
    await then?.(page, state);
    await settle(page);
  };
  const start = async (page) => { await edit(MINE)(page); await press(page, 'Trợ lý quy trình'); await settle(page); };
  const fresh = (answer, then) => async (page, state) => {
    await open(page);
    await press(page, 'Tạo mới');
    await press(page, /^Nói việc bạn cần/);
    await page.getByRole('textbox', { name: 'Nói điều bạn muốn đổi' }).waitFor();
    if (answer) {
      await say(page, state, 'Mình có một đống hoá đơn PDF, muốn gom số tiền, ngày và người bán vào một bảng Excel');
      await tell(page, state, answer);
    }
    await settle(page);
    await then?.(page);
    await settle(page);
  };
  const EN = 'Làm thêm bản tiếng Anh cho biên bản, để gửi khách bên Singapore';
  const sick = flows({ graphs: [broken(mine())], problems: { mine: [NO_WIRE, NO_PLACE] } });
  return [
    ['assist-start', flows(), start],
    ['assist-start-new', flows(), fresh()],
    ['assist-start-wrong', sick, start],
    ['assist-start-failed', flows({ runs: [{ ...RUNS.failed, workflow: 'mine' }] }), start],
    ['assist-explain', flows(), talk('Quy trình này làm gì vậy?', EXPLAINED)],
    ['assist-ask', flows(), talk('Dịch sang tiếng Anh giúp mình', WHICH)],
    ['assist-waiting', flows(), talk(EN)],
    ['assist-work', flows(), talk(EN, englishHalfway)],
    ['assist-preview', flows(), talk(EN, english)],
    ['assist-preview-more', flows(), talk(EN, english, async (page) => { await press(page, 'Xem cả đoạn'); await page.getByText('Đã sửa bản nháp').click(); await page.getByRole('button', { name: 'Đổi Biên bản tiếng Việt' }).click(); })],
    ['assist-preview-closed', flows(), talk(EN, english, (page) => press(page, 'Đóng trợ lý'))],
    ['assist-preview-own', flows({ graphs: [{ ...MEETING }] }), async (page, state) => {
      await edit('Biên bản cuộc họp')(page);
      await press(page, 'Trợ lý quy trình');
      await say(page, state, EN);
      await tell(page, state, english);
      await settle(page);
    }],
    ['assist-remove', flows(), talk('Bỏ bớt bước cho nhanh', shorter)],
    ['assist-applied', flows(), talk(EN, english, (page) => press(page, 'Áp dụng'))],
    ['assist-fix', sick, talk('Sao chưa chạy được?', repair)],
    ['assist-fix-applied', sick, talk('Sao chưa chạy được?', repair, async (page, state) => { state.workflows.problems = { mine: [NO_PLACE] }; await press(page, 'Áp dụng'); })],
    ['assist-new-draft', flows(), fresh(bills(TO_TABLE))],
    ['assist-new-made', flows(), fresh(bills(TO_TABLE), (page) => press(page, 'Áp dụng'))],
    ['assist-cannot', flows(), talk('Xong thì tự đăng lên trang Facebook công ty', CANNOT)],
    ['assist-too-much', flows(), talk('Làm thêm bản tiếng Anh, tiếng Nhật, tóm tắt cho sếp, bảng việc cho từng người và lịch nhắc hạn', TOO_MUCH)],
    ['assist-failed', flows(), talk(EN, BROKE)],
    ['assist-stopped', flows(), talk(EN, englishHalfway, (page) => press(page, 'Dừng trả lời'))],
    ['assist-about', flows(), async (page) => { await start(page); await page.locator('.react-flow__node[data-id="fix"]').click({ position: { x: 40, y: 10 } }); await settle(page); }],
    ['assist-locked', { ...flows(), models: modelsView() }, start],
  ];
}
