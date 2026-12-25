// The message box in a real browser: files at the caret, undo, line ends, pasting and an input method.
import { sendEvent } from './fake-chats.mjs';
import { fakeGoSide } from './fake-go-side.mjs';

export async function checkMessageBox(browser, address, expect) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.on('pageerror', (error) => expect(`no error in the page: ${error.message}`, false));
  const go = fakeGoSide();
  const sent = [];
  await go.attach(page);
  page.on('request', (request) => {
    const args = request.url().includes('/wails/') ? request.postDataJSON?.()?.args : undefined;
    if (args?.methodName?.endsWith('SendMessage')) sent.push(args.args);
  });
  await page.goto(address);
  await page.getByRole('button', { name: 'Trò chuyện mới', exact: true }).click();
  const field = page.getByRole('textbox', { name: 'Tin nhắn' });
  const pills = field.locator('[data-token]');
  const text = async () => (await field.evaluate((e) => e.innerText)).replaceAll('\u00a0', ' ').trim();
  const undo = process.platform === 'darwin' ? 'Meta+z' : 'Control+z';
  const attach = async () => {
    const before = await pills.count();
    await page.getByRole('button', { name: /^Thêm tệp/ }).click();
    await pills.nth(before).waitFor();
  };

  await field.pressSequentially('Tóm tắt giúp mình');
  for (let i = 0; i < ' giúp mình'.length; i++) await page.keyboard.press('ArrowLeft');
  await page.keyboard.type(' ');
  await attach();
  await page.keyboard.type('nay');
  expect(`a file goes to the caret and typing goes on after it (${await text()})`, /Tóm tắt\s+bao-gia-thang-12\s*\.docx\s+nay giúp mình/.test(await text()));
  await page.keyboard.press(undo);
  const once = await text();
  expect(`undo takes back what was typed and leaves the file (${once})`, !once.includes('nay') && (await pills.count()) === 1);
  await page.keyboard.press(undo);
  expect(`undo takes back the file as well (${await text()})`, (await pills.count()) === 0 && (await text()).startsWith('Tóm tắt'));
  await page.keyboard.press(process.platform === 'darwin' ? 'Meta+Shift+z' : 'Control+y');
  expect('redo brings it back', (await pills.count()) === 1);
  expect('the name of a file cannot be changed', !(await pills.first().evaluate((e) => e.isContentEditable)));
  await pills.first().getByRole('button', { name: /^Bỏ tệp/ }).click();
  expect('the cross removes the file and the caret stays in the box', (await pills.count()) === 0 && (await field.evaluate((e) => e === document.activeElement)));

  await field.fill('');
  await attach();
  await page.keyboard.press('Backspace');
  await page.keyboard.press('Backspace');
  expect('Backspace removes a file', (await pills.count()) === 0);

  await field.evaluate((e) => {
    const data = new DataTransfer();
    data.setData('text/html', '<b>đậm</b><img src=x>');
    data.setData('text/plain', 'dòng một\ndòng hai');
    e.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await page.keyboard.press(process.platform === 'darwin' ? 'Meta+b' : 'Control+b');
  await page.keyboard.press('Shift+Enter');
  await page.keyboard.type('dòng ba ');
  expect('pasting and shortcuts bring no formatting', (await field.locator('b, img, strong').count()) === 0);

  // Only Chromium lets a script compose a word.
  if (browser.browserType().name() === 'chromium') {
    const ime = await page.context().newCDPSession(page);
    await ime.send('Input.imeSetComposition', { text: 'tieng', selectionStart: 5, selectionEnd: 5 });
    await page.keyboard.press('Enter');
    expect('Enter during a composition sends nothing', sent.length === 0);
    await ime.send('Input.imeSetComposition', { text: 'tiếng', selectionStart: 5, selectionEnd: 5 });
    await ime.send('Input.insertText', { text: 'tiếng' });
  } else await page.keyboard.type('tiếng');
  await page.waitForTimeout(50);
  go.state.attachments = ['ghi-chu.md'];
  await attach();
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Dừng trả lời' }).waitFor();
  const [, , message, , , tokens] = sent[0] ?? [];
  expect(`lines, the composed word and the file reach Go (${JSON.stringify(message)})`, /^dòng một\ndòng hai\ndòng ba (tiếng ?)+\[\[file:1\]\]$/.test(message) && tokens.join() === 'token-ghi-chu.md');
  expect('the bubble shows the file at its place', (await page.getByRole('main').getByRole('button', { name: 'Tệp ghi-chu.md' }).count()) === 1 && (await text()) === '');

  await field.pressSequentially('So sánh');
  await sendEvent(page, 'file.dropped', { part: 'chat', files: ['bao-gia-an-khang.xlsx', 'bao-gia-minh-phat.docx'].map((name) => ({ token: name, name })) });
  await pills.nth(1).waitFor();
  await page.keyboard.type('nhé');
  expect(`dropped files stand in the sentence in their order (${await text()})`, /^So sánh\s*bao-gia-an-khang\s*\.xlsx\s+bao-gia-minh-phat\s*\.docx\s+nhé$/.test(await text()));

  const opened = await page.evaluate(() => {
    const data = new DataTransfer();
    data.items.add(new File(['x'], 'x.txt'));
    return document.body.dispatchEvent(new DragEvent('drop', { dataTransfer: data, bubbles: true, cancelable: true }));
  });
  expect('a dropped file does not open in the window', !opened);
  await page.close();
}
