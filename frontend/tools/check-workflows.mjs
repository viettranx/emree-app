// What people do on the canvas and in the form with a mouse and a keyboard, in a real browser.
import { checkAssist } from './check-assist.mjs';
import { fakeGoSide } from './fake-go-side.mjs';
import { fakeWorkflows, QUESTION, RUNS } from './fake-workflows.mjs';
import { edit, open } from './workflow-views.mjs';

const MINE = 'Biên bản họp giao ban';

export async function checkWorkflows(browser, address) {
  const faults = [];
  const start = async (more) => {
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
    page.setDefaultTimeout(5000);
    page.on('pageerror', (error) => faults.push(`workflow error ${error.message}`));
    const go = fakeGoSide({ workflows: fakeWorkflows(more) });
    await go.attach(page);
    await page.goto(address);
    return { page, state: go.state, all: go.state.workflows, graph: (id = 'mine') => go.state.workflows.graphs.find((one) => one.id === id) };
  };
  const expect = (ok, what) => ok || faults.push(`workflow: ${what}`);
  const middle = async (locator) => {
    const box = await locator.boundingBox();
    return [box.x + box.width / 2, box.y + box.height / 2];
  };
  const drag = async (page, from, to) => {
    await page.mouse.move(...from);
    await page.mouse.down();
    await page.mouse.move((from[0] + to[0]) / 2, (from[1] + to[1]) / 2, { steps: 4 });
    await page.mouse.move(...to, { steps: 4 });
    await page.mouse.up();
  };
  const port = (page, node, id) => page.locator(`.react-flow__node[data-id="${node}"] .react-flow__handle[data-handleid="${id}"]`);
  const stored = (page) => page.waitForTimeout(1000);

  {
    const { page, graph } = await start();
    await open(page);
    await page.getByRole('button', { name: 'Thêm lựa chọn cho Biên bản cuộc họp', exact: true }).click();
    expect((await page.getByRole('menuitem', { name: 'Khôi phục bản gốc' }).count()) === 0, 'one of the app cannot be restored');
    await page.keyboard.press('Escape');
    await page.getByRole('button', { name: `Thêm lựa chọn cho ${MINE}` }).click();
    await page.getByRole('menuitem', { name: 'Khôi phục bản gốc' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Khôi phục', exact: true }).click();
    await page.getByText('Đã khôi phục bản gốc').first().waitFor().catch(() => expect(false, 'restoring is told'));
    expect(graph().name === MINE && !graph().groups && !graph().nodes.some(({ disabled }) => disabled), 'the original is back under the name of the person');
    await page.close();
  }
  {
    const { page } = await start();
    await open(page);
    const card = page.getByRole('listitem', { name: MINE });
    await card.click({ position: { x: 200, y: 70 } });
    await page.locator('.react-flow__node').first().waitFor().catch(() => expect(false, 'a click on a card opens the workflow'));
    await page.close();
  }
  {
    const { page, all, graph } = await start();
    await edit(MINE)(page);
    const node = page.locator('.react-flow__node[data-id="name"]');
    const [x, y] = await middle(node);
    const before = graph().nodes.find(({ id }) => id === 'name').pos;
    await drag(page, [x, y - 6], [x + 40, y + 50]);
    await stored(page);
    expect(graph().nodes.find(({ id }) => id === 'name').pos[1] > before[1], 'a dragged node is stored where it was dropped');
    await page.locator('.react-flow__pane').click({ position: { x: 500, y: 700 } });
    await page.keyboard.press('ControlOrMeta+z');
    await stored(page);
    expect(graph().nodes.find(({ id }) => id === 'name').pos[1] === before[1], 'undo puts it back in one step');

    await drag(page, await middle(port(page, 'name', 't')), await middle(port(page, 'write', 'a')));
    await page.getByText(/Ô này nhận .+, không nhận chữ/).first().waitFor().catch(() => expect(false, 'a wire that does not fit says why'));
    expect(!graph().edges.includes('name.t>write.a'), 'a wire that does not fit is refused');
    await drag(page, await middle(port(page, 'words', 't')), await middle(port(page, 'file', 'v_name')));
    await stored(page);
    expect(graph().edges.includes('words.t>file.v_name') && !graph().edges.includes('name.t>file.v_name'), 'a wire that fits takes the place of the old one');

    const [px, py] = await middle(port(page, 'facts', 'r'));
    await drag(page, [px, py], [px + 60, py + 180]);
    await page.getByRole('dialog').or(page.getByRole('listbox')).first().waitFor().catch(() => {});
    const count = graph().nodes.length;
    await page.keyboard.type('hiện');
    await page.keyboard.press('Enter');
    await stored(page);
    expect(graph().nodes.length === count + 1 && graph().edges.some((edge) => /^facts\.r>out/.test(edge) || (edge.startsWith('facts.r>') && !edge.includes('file.'))), 'a wire dropped on nothing offers nodes and ties the new one');
    expect(all.saves > 0, 'changes are stored by themselves');
    await page.close();
  }
  {
    const { page, graph } = await start();
    await edit(MINE)(page);
    await page.locator('.react-flow__node[data-id="sum"]').click({ position: { x: 60, y: 16 } });
    const box = page.getByRole('textbox', { name: 'Lời dặn', exact: true });
    await box.click();
    await page.keyboard.press('ControlOrMeta+a');
    await page.keyboard.press('Backspace');
    await page.keyboard.type('Tóm tắt giúp ');
    await page.getByRole('button', { name: 'Chèn' }).first().click();
    await page.getByRole('menuitem', { name: 'Tên cuộc họp' }).click();
    await page.keyboard.type(' nhé');
    await page.keyboard.press('Enter');
    await page.keyboard.type('Xong');
    await stored(page);
    const { params } = graph().nodes.find(({ id }) => id === 'sum');
    expect(graph().nodes.some(({ id }) => id === 'sum'), 'Backspace in a text does not delete the node');
    expect(JSON.stringify(params.prompt) === JSON.stringify([{ text: 'Tóm tắt giúp ' }, { var: 'v_1', label: 'Tên cuộc họp' }, { text: ' nhé\nXong' }]), `the prompt is stored as typed: ${JSON.stringify(params.prompt)}`);
    expect(graph().edges.includes('name.t>sum.v_1'), 'a value put into a text brings its wire');
    await page.getByRole('button', { name: 'Đóng bảng bên' }).click();
    await page.locator('.react-flow__node[data-id="said"]').focus();
    await page.keyboard.press('Enter');
    await page.keyboard.press('Delete');
    await stored(page);
    expect(!graph().nodes.some(({ id }) => id === 'said'), 'a node is chosen and removed with the keyboard');
    await page.close();
  }
  {
    const { page, all } = await start({ runs: [RUNS.asking], questions: [QUESTION] });
    await open(page);
    await page.getByRole('button', { name: `Dùng ${MINE}` }).click();
    await page.getByRole('textbox', { name: 'Người duyệt' }).fill('Hoa');
    for (const tick of await page.getByRole('checkbox').all()) await tick.click();
    await page.getByRole('button', { name: 'Đúng rồi, chạy tiếp' }).click();
    await page.waitForTimeout(150);
    expect(all.answers[0]?.ok === true && all.answers[0].fields?.who === 'Hoa', 'the answer to a question reaches the run');
    await page.close();
  }
  await checkAssist(start, expect);
  return faults;
}
