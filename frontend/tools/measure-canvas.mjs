// Measures how smoothly a canvas with 75 nodes moves and zooms. Usage: pnpm run build && node tools/measure-canvas.mjs [--webkit]
import { withBuiltPage } from './built-page-in-browser.mjs';
import { fakeGoSide } from './fake-go-side.mjs';
import { fakeWorkflows, MEETING, mine } from './fake-workflows.mjs';
import { edit } from './workflow-views.mjs';

const COPIES = 5;
const copy = (n) => ({
  nodes: MEETING.nodes.map((node) => ({ ...node, id: `${node.id}${n}`, pos: [node.pos[0], node.pos[1] + n * 760] })),
  edges: MEETING.edges.map((edge) => edge.replace(/^(\w+)\.(\w+)>(\w+)\./, `$1${n}.$2>$3${n}.`)),
});
const parts = Array.from({ length: COPIES }, (_, n) => copy(n));
const extra = Array.from({ length: 5 }, (_, i) => ({ id: `extra${i}`, type: 'in.text@1', pos: [i * 300, COPIES * 760] }));
const big = mine({ nodes: [...parts.flatMap(({ nodes }) => nodes), ...extra], edges: parts.flatMap(({ edges }) => edges), groups: [], notes: [] });

/** Counts the time between frames while `work` goes on. */
async function frames(page, work) {
  await page.evaluate(() => {
    window.times = [];
    let last = performance.now();
    const step = (now) => { window.times.push(now - last); last = now; window.frame = requestAnimationFrame(step); };
    window.frame = requestAnimationFrame(step);
  });
  await work();
  const times = (await page.evaluate(() => { cancelAnimationFrame(window.frame); return window.times.slice(1); })).sort((a, b) => a - b);
  const at = (part) => times[Math.min(times.length - 1, Math.floor(times.length * part))].toFixed(1);
  return `${times.length} frames, middle ${at(0.5)} ms, 95% ${at(0.95)} ms, longest ${at(1)} ms, over 33 ms: ${times.filter((one) => one > 33.4).length}`;
}

await withBuiltPage(async (browser, address) => {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  await fakeGoSide({ workflows: fakeWorkflows({ graphs: [big] }) }).attach(page);
  await page.goto(address);
  const started = Date.now();
  await edit(big.name)(page);
  console.log(`${browser.browserType().name()} ${browser.version()}: ${big.nodes.length} nodes, ${big.edges.length} wires, shown after ${Date.now() - started} ms (300 ms of it is waiting)`);
  const pane = await page.locator('.react-flow__pane').boundingBox();
  const [x, y] = [pane.x + pane.width / 2, pane.y + pane.height / 2];
  const wheel = async (steps, dx, dy, key) => {
    await page.mouse.move(x, y);
    if (key) await page.keyboard.down(key);
    for (let i = 0; i < steps; i++) { await page.mouse.wheel(dx, dy); await page.waitForTimeout(16); }
    if (key) await page.keyboard.up(key);
  };
  console.log('move, far away:', await frames(page, () => wheel(60, 6, 6)));
  console.log('zoom in:', await frames(page, () => wheel(40, 0, -30, 'Control')));
  console.log('move, close:', await frames(page, () => wheel(60, 8, 8)));
  console.log('zoom out:', await frames(page, () => wheel(40, 0, 30, 'Control')));
  await page.getByRole('button', { name: 'Xem hết' }).click();
  await page.waitForTimeout(400);
  const node = await page.locator('.react-flow__node[data-id="fix2"]').boundingBox();
  console.log('drag a node:', await frames(page, async () => {
    await page.mouse.move(node.x + 20, node.y + 6);
    await page.mouse.down();
    for (let i = 0; i < 60; i++) { await page.mouse.move(node.x + 20 + i * 3, node.y + 6 + i); await page.waitForTimeout(16); }
    await page.mouse.up();
  }));
}, process.argv.includes('--webkit') ? 'webkit' : 'chromium');
