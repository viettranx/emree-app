// The web with a real keyboard and mouse: the globe, the list of websites, the sources and the lists in the settings.
import { fakeGoSide } from './fake-go-side.mjs';

export async function checkWeb(browser, address) {
  const faults = [];
  const expect = (what, passed) => {
    console.log(passed ? 'ok  ' : 'FAIL', what);
    if (!passed) faults.push(`web: ${what}`);
  };
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.on('pageerror', (error) => faults.push(`web: error ${error.message}`));
  const outside = [];
  page.on('request', (request) => request.url().startsWith(address) || outside.push(request.url()));
  const go = fakeGoSide();
  await go.attach(page);
  await page.goto(address);
  const focused = () => page.evaluate(() => document.activeElement?.getAttribute('aria-label') || document.activeElement?.textContent);
  const open = (title) => page.getByRole('region', { name: 'Trò chuyện gần đây' }).getByRole('button', { name: title }).first().click();
  const globe = page.getByRole('button', { name: 'Dùng web', exact: true });
  const settle = () => page.waitForTimeout(150);

  await open('Card RTX 5070');
  const chevron = page.getByRole('button', { name: 'Trang web được mở' });
  await chevron.focus();
  await page.keyboard.press('Enter');
  const box = page.getByRole('dialog', { name: 'Trang web được mở' });
  await box.getByText('Và 10 trang').waitFor();
  const gap = async () => (await chevron.boundingBox()).y - ((await box.boundingBox()).y + (await box.boundingBox()).height);
  expect(`the list stands just above its button (${await gap()})`, Math.abs((await gap()) - 4) < 1.5);
  await box.getByRole('button', { name: 'Không cho mở techpowerup.com nữa' }).click();
  await settle();
  expect('a website is taken back, the list stays on its button and keeps the keyboard', go.state.web.chats.web_answer.sites.length === 1 && Math.abs((await gap()) - 4) < 1.5 && (await focused()) === 'Quản lý trang web');
  await page.keyboard.press('Escape');
  expect('Escape closes the list and returns focus', (await box.count()) === 0 && (await focused()) === 'Trang web được mở');

  await page.getByRole('main').getByRole('button', { name: /^Nguồn 1/ }).first().click();
  await settle();
  expect('a mark in the text opens its page through Go', JSON.stringify(go.state.opened) === '[["web_answer",2,1]]');
  await globe.focus();
  await page.keyboard.press('Space');
  await settle();
  expect('Space switches the globe off, and with it every website', (await globe.getAttribute('aria-pressed')) === 'false' && (await chevron.count()) === 0 && !go.state.web.chats.web_answer.on);
  expect('the footer follows', (await page.getByRole('contentinfo').textContent()).includes('Đang làm việc ngoại tuyến'));

  await globe.click();
  await chevron.click();
  await page.getByRole('button', { name: 'Quản lý trang web' }).click();
  await page.getByRole('button', { name: 'Chặn trang' }).focus();
  await page.keyboard.press('Enter');
  await page.keyboard.type('tiktok.com');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Bỏ chặn tiktok.com' }).waitFor();
  expect('a website is blocked with the keyboard alone', (await page.getByRole('dialog').count()) === 0 && (await focused()) === 'Chặn trang');
  await page.getByRole('button', { name: 'Bỏ nvidia.com' }).click();
  await page.getByRole('button', { name: 'Bỏ khỏi danh sách' }).click();
  await settle();
  expect('the keyboard goes on after a website was taken off the list', (await page.getByRole('button', { name: 'Bỏ nvidia.com' }).count()) === 0 && (await focused()) === 'Thêm trang');
  expect(`nothing is loaded from the network (${outside.length})`, outside.length === 0);
  await page.close();
  return faults;
}
