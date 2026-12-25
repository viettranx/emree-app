// Asks the assistant beside the canvas for changes and takes them, in a real browser.
import { MEETING } from './fake-workflows.mjs';
import { press, say } from './assist-views.mjs';
import { english, EXPLAINED, tell } from './fake-assistant.mjs';
import { edit, open } from './workflow-views.mjs';

const has = (graph, id) => graph.nodes.some((node) => node.id === id);
const FIELD = { name: 'Nói điều bạn muốn đổi' };

export async function checkAssist(start, expect) {
  {
    const { page, state, all, graph } = await start();
    await edit('Biên bản họp giao ban')(page);
    await press(page, 'Trợ lý quy trình');
    await page.locator('.react-flow__node[data-id="fix"]').click({ position: { x: 40, y: 10 } });
    await say(page, state, 'Làm thêm bản tiếng Anh');
    expect(all.asked[0].about.join() === 'fix' && all.asked[0].graph.id === 'mine', 'the question carries the graph and the chosen node');
    await page.locator('.react-flow__node[data-id="fix"]').click({ position: { x: 40, y: 10 } });
    await page.keyboard.press('Delete');
    await page.keyboard.press('ControlOrMeta+z');
    expect(has(graph(), 'fix') && (await page.locator('.react-flow__node[data-id="fix"]').count()) === 1, 'keys change nothing while the assistant works');
    await tell(page, state, english, 5);
    await tell(page, state, { state: 'working', text: 'cũ' }, 4);
    await page.waitForTimeout(1200);
    expect((await page.getByText('cũ', { exact: true }).count()) === 0, 'an older event is ignored');
    expect(await page.getByRole('button', { name: 'Chạy', exact: true }).isDisabled(), 'a draft cannot be run');
    expect((await page.locator('.react-flow__node').getByText('Mới', { exact: true }).count()) === 3, 'new nodes of a draft are marked');
    expect(all.saves === 0, 'a draft is not stored');
    const before = await page.locator('.react-flow__viewport').getAttribute('style');
    await page.getByRole('button', { name: 'Mới Dịch sang tiếng Anh' }).click();
    await page.waitForTimeout(100);
    expect(before !== (await page.locator('.react-flow__viewport').getAttribute('style')), 'a change leads to its node');
    await press(page, 'Áp dụng');
    await page.waitForTimeout(1000);
    expect(has(graph(), 'translate_1') && all.saves === 1, 'a draft that is taken is stored once');
    await page.getByRole('complementary', { name: 'Trợ lý quy trình' }).getByRole('button', { name: 'Hoàn tác' }).click();
    await page.waitForTimeout(1000);
    expect(!has(graph(), 'translate_1') && graph().nodes.length === MEETING.nodes.length, 'one undo takes all of it back');
    await say(page, state, 'Thôi, giải thích đi');
    await page.getByRole('radio', { name: 'Dùng' }).click();
    await page.waitForTimeout(100);
    expect(all.stopped.join() === 'answer-2', 'leaving the editor stops the answer');
    await page.close();
  }
  {
    const { page, state, all, graph } = await start();
    await edit('Biên bản cuộc họp')(page);
    await press(page, 'Trợ lý quy trình');
    await say(page, state, 'Làm thêm bản tiếng Anh');
    await tell(page, state, english);
    await press(page, 'Lưu thành bản của tôi');
    await page.getByText('Đã lưu thành quy trình của bạn').waitFor();
    expect(has(graph('made-1'), 'translate_1') && !has(graph('meeting-minutes'), 'translate_1'), 'the draft of a built-in workflow becomes an own one');
    expect(await page.getByText('Làm thêm bản tiếng Anh').isVisible(), 'the conversation goes on beside the own one');
    await say(page, state, 'Giải thích đi');
    await tell(page, state, EXPLAINED);
    expect(all.asked[1].graph.id === 'made-1' && all.asked[1].turns.length === 2, 'what was said goes along');
    await page.close();
  }
  {
    const { page, all } = await start();
    await open(page);
    await press(page, 'Tạo mới');
    await press(page, /^Nói việc bạn cần/);
    const field = page.getByRole('textbox', FIELD);
    await field.waitFor();
    await page.waitForTimeout(100);
    expect(await field.evaluate((e) => e === document.activeElement), 'the person can type at once');
    const ime = await page.context().newCDPSession(page);
    await ime.send('Input.imeSetComposition', { text: 'tieng', selectionStart: 5, selectionEnd: 5 });
    await page.keyboard.press('Enter');
    expect(all.asked.length === 0, 'Enter during a composition sends nothing');
    await ime.send('Input.imeSetComposition', { text: 'tiếng', selectionStart: 5, selectionEnd: 5 });
    await ime.send('Input.insertText', { text: 'tiếng' });
    await page.waitForTimeout(50);
    await page.keyboard.press('Shift+Enter');
    await page.keyboard.type('Anh');
    await page.keyboard.press('Enter');
    await page.waitForTimeout(150);
    expect(/^(tiếng)+\nAnh$/.test(all.asked[0]?.text), `the composed word reaches Go: ${JSON.stringify(all.asked[0]?.text)}`);
    await page.close();
  }
}
