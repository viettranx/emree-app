// The first start from the first page to the open app, with the keyboard for the choice of the model.
import { sendEvent } from './fake-chats.mjs';
import { fakeGoSide } from './fake-go-side.mjs';
import { modelsView } from './fake-models.mjs';

export async function checkWelcome(browser, address) {
  const faults = [];
  const expect = (what, passed) => {
    console.log(passed ? 'ok  ' : 'FAIL', what);
    if (!passed) faults.push(`welcome: ${what}`);
  };
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.on('pageerror', (error) => faults.push(`welcome: error ${error.message}`));
  const id = 'gemma-4-12b-q4';
  const go = fakeGoSide({ settings: { 'app.welcomed': false }, models: modelsView({ usable: 11 * 1024 ** 3, best: [id] }) });
  await go.attach(page);
  await page.goto(address);
  const press = (name) => page.getByRole('button', { name, exact: true }).click();
  const second = page.getByText('Gỡ băng ghi âm');
  const opacity = () => second.evaluate((el) => Number(getComputedStyle(el.closest('li')).opacity));
  await second.hover({ force: true });
  await page.waitForTimeout(5200);
  expect('the jobs move on by themselves, also under the mouse', (await opacity()) === 1);
  await page.getByRole('button', { name: 'Nhóm việc 2/2' }).click();
  await page.waitForTimeout(5200);
  expect('they go on after a click on a dot', (await opacity()) === 0);
  await press('Bắt đầu');
  expect('the app cannot be reached during the first steps', (await page.getByRole('navigation').count()) === 0);
  await press('Tiếp tục');
  expect('the suggestion is chosen', await page.getByRole('radio', { name: /Gemma 4 12B/ }).isChecked());
  expect('a model that is too big cannot be chosen', await page.getByRole('radio', { name: /Gemma 4 26B/ }).isDisabled());
  await page.getByRole('radio', { name: /Gemma 4 12B/ }).press('ArrowUp');
  expect('the arrow keys choose another model', !(await page.getByRole('radio', { name: /Gemma 4 12B/ }).isChecked()));
  await page.getByRole('radio', { name: /Gemma 4 12B/ }).check({ force: true });
  await page.getByRole('button', { name: /Tải về 7/ }).click();
  await page.getByText('Đang chờ tới lượt').waitFor();
  const model = go.state.models.models.find((one) => one.id === id);
  await sendEvent(page, 'download.progress', { id, bytes_done: model.size / 2, bytes_total: model.size, speed: 11_000_000, state: 'running' });
  await page.getByText('50%', { exact: true }).waitFor();
  expect('the app stays closed during the download', await page.getByRole('button', { name: 'Vào app' }).isDisabled());
  const panel = page.locator('main section');
  const before = await panel.boundingBox();
  await page.evaluate(() => {
    window.seen = [];
    const look = () => { window.seen.push(document.querySelector('h1')?.textContent); window.looking = requestAnimationFrame(look); };
    look();
  });
  Object.assign(model, { download: null, installed: true, used_for: ['chat'] });
  await sendEvent(page, 'download.progress', { id, bytes_done: model.size, bytes_total: model.size, speed: 0, state: 'done' });
  await page.getByText('Đã có trên máy').waitFor();
  await page.waitForTimeout(300);
  const after = await panel.boundingBox();
  const seen = await page.evaluate(() => (cancelAnimationFrame(window.looking), [...new Set(window.seen)]));
  expect(`the finished download changes the page once (${seen.join(' | ')})`, seen.length === 2);
  expect(`the panel stays where it is (${before.y} ${before.height}, ${after.y} ${after.height})`, Math.abs(before.y - after.y) < 1 && Math.abs(before.height - after.height) < 1);
  await page.getByRole('button', { name: 'Vào app' }).click();
  await page.getByRole('navigation', { name: 'Điều hướng chính' }).waitFor();
  expect('the first steps are remembered as finished', go.state.settings['app.welcomed'] === true);
  await page.close();
  return faults;
}
