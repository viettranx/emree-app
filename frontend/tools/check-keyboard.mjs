// Real key presses and live system changes, which the unit tests cannot show.
import { fakeGoSide } from './fake-go-side.mjs';

export async function checkKeyboard(browser, address) {
  const faults = [];
  const expect = (what, passed) => {
    console.log(passed ? 'ok  ' : 'FAIL', what);
    if (!passed) faults.push(`keyboard: ${what}`);
  };
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, colorScheme: 'light' });
  const go = fakeGoSide();
  await go.attach(page);
  await page.goto(address);
  const focused = () => page.evaluate(() => document.activeElement?.getAttribute('aria-label') || document.activeElement?.textContent);
  const isDark = () => page.evaluate(() => document.documentElement.classList.contains('dark'));
  const send = (name) => page.evaluate((event) => window._wails.dispatchWailsEvent({ name: event, data: null }), name);

  await page.getByRole('button', { name: 'Thu gọn' }).waitFor();
  await page.keyboard.press('Tab');
  expect('Tab shows the tooltip of the first button', (await page.getByRole('tooltip').textContent()) === 'Thu gọn');
  await page.getByRole('button', { name: 'Cài đặt', exact: true }).focus();
  await page.keyboard.press('Enter');
  expect('focus moves to the settings page', (await focused()) === 'Cài đặt');

  await page.emulateMedia({ colorScheme: 'dark' });
  await page.waitForTimeout(50);
  expect('"Theo máy" follows the system live', await isDark());
  await page.getByRole('radio', { name: 'Theo máy' }).focus();
  await page.keyboard.press('ArrowRight');
  await page.waitForTimeout(100);
  expect('arrow keys pick a theme and it is saved', !(await isDark()) && go.state.settings['ui.theme'] === 'light');
  await page.getByRole('switch', { name: 'Tự mở app khi bật máy' }).focus();
  await page.keyboard.press('Space');
  await page.waitForTimeout(100);
  expect('Space turns the switch on', go.state.startAtLogin && (await page.getByRole('switch', { name: 'Tự mở app khi bật máy' }).getAttribute('aria-checked')) === 'true');
  go.state.settings = { ...go.state.settings, 'ui.theme': 'dark' };
  await send('settings.changed');
  await page.waitForTimeout(100);
  expect('settings.changed is followed', await isDark());

  await page.getByRole('button', { name: 'Thư mục được phép' }).click();
  await page.getByText('Hợp đồng', { exact: true }).waitFor();
  go.state.folders = go.state.folders.filter((folder) => folder.id !== '3');
  await send('grants.changed');
  await page.waitForTimeout(100);
  expect('grants.changed reloads the list', (await page.getByRole('main').getByRole('button', { name: /Thêm lựa chọn/ }).count()) === 2);

  const more = page.getByRole('button', { name: 'Thêm lựa chọn cho Hợp đồng' });
  await more.focus();
  await page.keyboard.press('Enter');
  await page.keyboard.press('Escape');
  expect('Escape closes the menu and returns focus', (await page.getByRole('menu').count()) === 0 && (await focused()) === 'Thêm lựa chọn cho Hợp đồng');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await page.waitForTimeout(100);
  expect('the menu changes the mode', go.state.folders[1].mode === 'read_write');

  const openDialog = async () => {
    await more.focus();
    for (const key of ['Enter', 'ArrowDown', 'Enter']) await page.keyboard.press(key);
    await page.getByRole('alertdialog').waitFor();
  };
  await openDialog();
  const stops = [];
  for (let i = 0; i < 4; i++) {
    stops.push(await focused());
    await page.keyboard.press('Tab');
  }
  expect(`focus stays in the dialog: ${stops.join(', ')}`, stops.join() === 'Huỷ,Bỏ quyền,Đóng,Huỷ');
  await page.keyboard.press('Escape');
  expect('Escape closes the dialog and returns focus', (await page.getByRole('alertdialog').count()) === 0 && (await focused()) === 'Thêm lựa chọn cho Hợp đồng');
  await openDialog();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  await page.waitForTimeout(100);
  expect('the folder is removed and focus stays on the page', go.state.folders.length === 1 && (await focused()) === 'Cho phép thêm thư mục');

  await page.getByRole('button', { name: 'Dữ liệu và dung lượng' }).click();
  await page.getByRole('button', { name: 'Xoá toàn bộ dữ liệu' }).focus();
  await page.keyboard.press('Enter');
  const red = page.getByRole('button', { name: 'Xoá tất cả' });
  await red.waitFor();
  const blocked = await red.isDisabled();
  await page.getByRole('checkbox').focus();
  await page.keyboard.press('Space');
  expect('Space ticks the box, which frees the red button', blocked && (await red.isEnabled()));
  go.state.report = { failed: [], kept: [], start_at_login: true, quitting: false };
  await red.press('Enter');
  await page.getByRole('button', { name: 'Đóng app' }).press('Enter');
  await page.waitForTimeout(100);
  expect('"Đóng app" asks Go to quit', go.state.quit);
  await page.close();
  return faults;
}
