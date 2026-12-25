// A download from start to end in a real browser, with animations on.
import { fakeGoSide } from './fake-go-side.mjs';
import { sendEvent } from './fake-chats.mjs';

export async function checkModels(browser, address) {
  const faults = [];
  const expect = (what, passed) => {
    console.log(passed ? 'ok  ' : 'FAIL', what);
    if (!passed) faults.push(`models: ${what}`);
  };
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.on('pageerror', (error) => faults.push(`models: error ${error.message}`));
  const go = fakeGoSide();
  await go.attach(page);
  await page.goto(address);
  const id = 'sea-lion-v5-9b-q4';
  const model = go.state.models.models.find((one) => one.id === id);
  const tell = (state, bytes_done, speed = 0) => sendEvent(page, 'download.progress', { id, bytes_done, bytes_total: model.size, speed, state });
  const place = (name) => page.getByRole('button', { name, exact: true }).click();
  const card = page.getByRole('article', { name: 'SEA-LION 9B', exact: true });

  await place('Mô hình');
  await card.getByRole('button', { name: /Tải về/ }).press('Enter');
  await tell('queued', 0);
  await card.getByText('Đang chờ tới lượt').waitFor();

  await page.evaluate(() => {
    window.touched = new Set();
    new MutationObserver((changes) => changes.forEach(({ target }) => window.touched.add((target.closest?.('article') ?? target.parentElement?.closest('article'))?.getAttribute('aria-label') ?? 'page')))
      .observe(document.querySelector('main'), { subtree: true, childList: true, characterData: true, attributes: true });
  });
  for (let i = 1; i <= 10; i++) await tell('running', model.size * 0.04 * i, 11_000_000);
  const touched = await page.evaluate(() => [...window.touched]);
  expect(`progress changes only its own card (${touched})`, touched.join() === 'SEA-LION 9B');
  expect('percent, speed and time are told', /40%/.test(await card.textContent()) && /11.MB\/s/.test(await card.textContent()) && /còn 6 phút/.test(await card.textContent()));
  expect('the line at the bottom says that a download is running', (await page.getByRole('contentinfo').textContent()).includes('Đang tải mô hình, 40%'));

  await place('Bắt đầu');
  model.download = { id, bytes_done: model.size * 0.4, bytes_total: model.size, speed: 0, state: 'running' };
  await tell('running', model.size / 2, 11_000_000);
  await place('Mô hình');
  await card.getByText(/5\d%/).waitFor();
  expect('the download is still there after another page', (await card.getByRole('progressbar').count()) === 1);
  model.download = null;
  model.installed = true;
  model.used_for = ['chat'];
  // Everything the page draws at the end of the download, frame by frame: from the download straight to the finished card.
  await page.evaluate(() => {
    window.seen = [];
    const look = () => { window.seen.push(document.querySelector('main').textContent); window.looking = requestAnimationFrame(look); };
    look();
  });
  await tell('done', model.size);
  await card.getByText('Đang dùng để trò chuyện').waitFor();
  const seen = await page.evaluate(() => (cancelAnimationFrame(window.looking), [...new Set(window.seen)]));
  expect(`nothing is drawn between the download and the finished card (${seen.length})`, seen.length <= 2);
  expect('a finished model is shown as installed', (await card.getByRole('progressbar').count()) === 0 && (await page.getByRole('contentinfo').textContent()).includes('ngoại tuyến'));
  await page.close();
  return faults;
}
