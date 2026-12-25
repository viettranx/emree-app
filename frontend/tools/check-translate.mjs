// A text and a document from start to end in a real browser, with animations on.
import { sendEvent } from './fake-chats.mjs';
import { fakeGoSide } from './fake-go-side.mjs';
import { DOCUMENTS, fakeTranslations, RESULTS } from './fake-translate.mjs';

export async function checkTranslate(browser, address) {
  const faults = [];
  const expect = (what, passed) => {
    console.log(passed ? 'ok  ' : 'FAIL', what);
    if (!passed) faults.push(`translate: ${what}`);
  };
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.on('pageerror', (error) => faults.push(`translate: error ${error.message}`));
  const go = fakeGoSide({ translate: fakeTranslations({ documents: [DOCUMENTS.queued], result: RESULTS.many }) });
  const { translate } = go.state;
  await go.attach(page);
  await page.goto(address);
  const main = page.getByRole('main');
  const button = (name) => main.getByRole('button', { name, exact: true });
  const place = (name) => page.getByRole('navigation').getByRole('button', { name, exact: true }).click();
  const focused = () => page.evaluate(() => document.activeElement?.getAttribute('aria-label') || document.activeElement?.textContent);

  await place('Dịch');
  await page.getByRole('button', { name: /^Dịch từ/ }).press('Enter');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  expect('the keyboard chooses a language, the other side makes room, focus returns', (await focused()) === 'Dịch từ: Tiếng Việt' && (await page.getByRole('button', { name: 'Dịch sang: Tiếng Anh' }).count()) === 1);
  await button('Đổi chiều dịch').press('Enter');
  expect('the swap button swaps', (await page.getByRole('button', { name: 'Dịch từ: Tiếng Anh' }).count()) === 1 && (await page.getByRole('button', { name: 'Dịch sang: Tiếng Việt' }).count()) === 1);

  await page.getByRole('textbox').fill('Hello');
  await button('Dịch').press('Enter');
  const piece = (paragraph, text, reset = false) => sendEvent(page, 'translate.text', { id: 'text', paragraph, text, reset });
  // Long enough for several lines: a word that stands may not move when others follow it.
  // Only WebKit, which draws the app on a Mac, moves words for a prettier last line, so that rule is looked at by itself.
  const moved = await page.evaluate(async () => {
    const say = (text, reset = false) => window._wails.dispatchWailsEvent({ name: 'translate.text', data: { id: 'text', paragraph: 0, text, reset } });
    const places = () => {
      const node = document.createTreeWalker(document.querySelector('[data-caret]').parentElement, NodeFilter.SHOW_TEXT).nextNode();
      return [...node.data.matchAll(/\S+/g)].map(({ index }) => {
        const range = document.createRange();
        range.setStart(node, index);
        range.setEnd(node, index + 1);
        const { x, y } = range.getBoundingClientRect();
        return `${Math.round(x)},${Math.round(y)}`;
      });
    };
    say('', true);
    while (!document.querySelector('[data-caret]')) await new Promise(requestAnimationFrame);
    let before = [];
    let moved = 0;
    for (const word of 'Kính gửi quý khách hàng, chúng tôi xin thông báo lô hàng của quý khách sẽ được giao trễ ba ngày so với dự kiến vì thời tiết xấu trên tuyến đường biển từ Hải Phòng vào thành phố Hồ Chí Minh, mong quý khách thông cảm cho sự chậm trễ ngoài ý muốn này.'.split(' ')) {
      say(`${word} `);
      await new Promise(requestAnimationFrame);
      await new Promise(requestAnimationFrame);
      const now = places();
      moved += before.filter((place, i) => place !== now[i]).length;
      before = now;
    }
    if (getComputedStyle(document.querySelector('[data-caret]').parentElement).textWrapStyle === 'pretty') return 'the last line is made pretty';
    return before.length < 40 ? `only ${before.length} words` : moved;
  });
  expect(`no word moves while the translation is written (${moved})`, moved === 0);
  await piece(0, 'Xin chào', true);
  await place('Bắt đầu');
  await piece(0, ' anh');
  await place('Dịch');
  expect('a text goes on while another page is open', (await page.getByRole('region', { name: 'Bản dịch' }).textContent()) === 'Xin chào anh' && (await page.getByRole('textbox').inputValue()) === 'Hello');
  expect('no copy button before the end', (await button('Sao chép bản dịch').count()) === 0);
  await sendEvent(page, 'translate.text_done', { id: 'text' });
  await button('Sao chép bản dịch').waitFor();
  expect('the checked text replaces the pieces', (await page.getByRole('region', { name: 'Bản dịch' }).textContent()).includes('24.500.000 đ'));

  await page.getByRole('radio', { name: 'Tài liệu' }).click();
  await button('Chọn tệp').press('Enter');
  await button('Dịch').press('Enter');
  const row = (name) => main.getByRole('listitem').filter({ hasText: name });
  const mine = row('hop-dong-thue-kho.docx');
  await mine.waitFor();
  const [run] = translate.documents;
  run.state = 'running';
  await sendEvent(page, 'translate.changed', { run: run.id });
  await mine.getByText('Đang đọc tài liệu').waitFor();
  await page.evaluate(() => {
    window.touched = new Set();
    new MutationObserver((changes) => changes.forEach(({ target }) => window.touched.add((target.closest?.('li') ?? target.parentElement?.closest('li'))?.querySelector('b')?.textContent ?? 'page')))
      .observe(document.querySelector('main'), { subtree: true, childList: true, characterData: true, attributes: true });
  });
  for (let i = 1; i <= 10; i++) await sendEvent(page, 'translate.progress', { run: run.id, done: i, total: 32, fraction: i * 0.03, problems: 0 });
  const touched = await page.evaluate(() => [...window.touched]);
  expect(`progress changes only its own row (${touched})`, touched.join() === run.name);

  await mine.getByRole('button', { name: 'Tạm dừng' }).press('Enter');
  await mine.getByText('Dịch xong đoạn này rồi dừng').waitFor();
  Object.assign(run, { state: 'paused', progress: 0.33 });
  await sendEvent(page, 'translate.changed', { run: run.id });
  await mine.getByRole('button', { name: 'Tiếp tục' }).waitFor();
  expect('a pause is told as "after this paragraph" until it is there', (await mine.getByText('Dịch xong đoạn này rồi dừng').count()) === 0);
  await place('Bắt đầu');
  await mine.getByRole('button', { name: 'Tiếp tục' }).press('Enter');
  await mine.getByText('Đang chờ tới lượt').waitFor();
  expect('a paused document goes on from the start page', run.state === 'queued');

  await place('Dịch');
  Object.assign(run, { state: 'done', progress: 1 });
  await sendEvent(page, 'translate.changed', { run: run.id });
  await mine.getByRole('button', { name: 'Mở', exact: true }).first().waitFor();
  expect('the result of a document opens when it is done, with few of many problems', (await mine.getByRole('listitem').count()) === 5);
  translate.saved = '';
  await mine.getByRole('button', { name: 'Lưu vào thư mục' }).first().press('Enter');
  await page.waitForTimeout(100);
  expect('a cancelled save says nothing', (await page.locator('.toast-in').count()) === 0);

  await button('Thêm từ').press('Enter');
  const dialog = page.getByRole('dialog');
  await page.keyboard.type('Party A');
  await page.keyboard.press('Tab');
  await page.keyboard.type('Bên A');
  await page.keyboard.press('Enter');
  await dialog.getByRole('cell', { name: 'Party A', exact: true }).waitFor();
  await dialog.getByRole('button', { name: /^Khi dịch sang/ }).press('Enter');
  await page.keyboard.press('Escape');
  expect('Escape closes only the list inside the dialog', (await page.getByRole('menu').count()) === 0 && (await dialog.count()) === 1);
  await dialog.getByRole('button', { name: 'Sửa từ Party A' }).press('Enter');
  await dialog.getByRole('checkbox').press('Space');
  await dialog.getByRole('button', { name: 'Lưu từ' }).press('Enter');
  await dialog.getByText('Giữ nguyên', { exact: true }).waitFor();
  expect('a changed word replaces the old one', translate.terms.length === 1 && translate.terms[0].do_not_translate);
  await page.keyboard.press('Escape');
  await dialog.waitFor({ state: 'detached' });
  expect('Escape closes the dialog and returns focus', (await focused()) === 'Sửa');
  await page.close();
  return faults;
}
