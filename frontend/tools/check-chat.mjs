// The motion, scrolling and sending of the chat screen in a real browser, with animations on.
import { fakeGoSide } from './fake-go-side.mjs';
import { sendEvent } from './fake-chats.mjs';
import { checkMessageBox } from './check-message-box.mjs';

export async function checkChat(browser, address) {
  const faults = [];
  const expect = (what, passed) => {
    console.log(passed ? 'ok  ' : 'FAIL', what);
    if (!passed) faults.push(`chat: ${what}`);
  };
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.on('pageerror', (error) => faults.push(`chat: error ${error.message}`));
  const outside = [];
  page.on('request', (request) => request.url().startsWith(address) || outside.push(request.url()));
  const go = fakeGoSide();
  await go.attach(page);
  await page.goto(address);
  const moving = () => page.evaluate(() => [...new Set(document.getAnimations().filter((a) => a.playState === 'running').map((a) => a.animationName ?? a.transitionProperty))]);
  const recent = (title) => page.getByRole('region', { name: 'Trò chuyện gần đây' }).getByRole('button', { name: title }).first();
  const field = page.getByRole('textbox', { name: 'Tin nhắn' });
  const wait = (ms) => page.waitForTimeout(ms);
  const left = () => page.evaluate(() => {
    const box = document.querySelector('main .overflow-y-auto');
    return Math.round(box.scrollHeight - box.scrollTop - box.clientHeight);
  });

  await recent('Cuộc trò chuyện rất dài').click();
  await page.getByText('Câu hỏi số 40').waitFor();
  await wait(100);
  expect('a long chat opens at its end', (await left()) < 2);
  await field.fill('Còn gì nữa không?');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Dừng trả lời' }).waitFor();
  expect('the message is sent and the field is empty', (await field.textContent()) === '');
  console.log('     moves while waiting:', (await moving()).join(', '));
  const session = 'long';
  const seq = 82;
  let n = 0;
  const say = (more) => sendEvent(page, 'chat.delta', { session, seq, n: ++n, text: '', thinking: '', ...more });
  await say({ thinking: 'Để mình nghĩ.' });
  console.log('     moves while thinking:', (await moving()).join(', '));
  await wait(2100);
  expect('the seconds of thinking count', /Đang suy nghĩ[23] giây/.test(await page.locator('summary').last().textContent()));

  const pill = page.locator('summary').last();
  await say({ thinking: '\nnghĩ thêm'.repeat(12) });
  const place = (await pill.boundingBox()).y;
  await pill.click();
  await wait(600);
  expect('opening the thinking does not move it, and offers the way down', Math.abs((await pill.boundingBox()).y - place) < 2 && (await page.getByRole('button', { name: 'Xuống mới nhất' }).count()) === 1);
  await pill.click();
  await wait(600);
  expect('closing it follows the answer again', (await left()) < 2 && (await page.getByRole('button', { name: 'Xuống mới nhất' }).count()) === 0);

  // Which elements the page changes while an answer is written: only the last message may.
  await page.evaluate(() => {
    window.touched = new Set();
    window.slow = [];
    const thread = document.querySelector('main .overflow-y-auto > div');
    new MutationObserver((changes) => changes.forEach(({ target }) => {
      const message = [...thread.children].findIndex((child) => child.contains(target));
      window.touched.add(message - thread.children.length);
    })).observe(thread, { subtree: true, childList: true, characterData: true, attributes: true });
    new PerformanceObserver((list) => list.getEntries().forEach((entry) => window.slow.push(Math.round(entry.duration)))).observe({ type: 'longtask' });
  });
  for (let i = 0; i < 60; i++) await say({ text: i % 6 === 5 ? '\n\n- mục mới ' : `từ thứ ${i} trong câu ` });
  await wait(50);
  console.log('     moves while writing:', (await moving()).join(', '));
  expect('the caret stands at the end of the text', (await page.locator('[data-caret]').count()) === 1);
  const { touched, slow } = await page.evaluate(() => ({ touched: [...window.touched], slow: window.slow }));
  expect(`only the last message changes (${touched})`, touched.join() === '-1');
  expect(`no long tasks while writing (${slow.join(', ') || 'none'})`, slow.length === 0);
  expect('the view follows the answer', (await left()) < 2);

  await page.mouse.move(700, 400);
  await page.mouse.wheel(0, -40);
  await wait(150);
  const before = await left();
  await say({ text: '\n\nmột đoạn\n\nhai đoạn\n\nba đoạn' });
  await wait(100);
  expect('scrolling up a little stops the following', before > 20 && (await left()) > before);
  await page.getByRole('button', { name: 'Xuống mới nhất' }).click();
  await wait(900);
  expect('the button leads back down and goes away', (await left()) < 2 && (await page.getByRole('button', { name: 'Xuống mới nhất' }).count()) === 0);

  await recent('Báo giá').click();
  await page.getByText('24.500.000 đ').waitFor();
  await say({ text: '\n\nviết khi đang xem chỗ khác' });
  await recent('Cuộc trò chuyện rất dài').click();
  await page.getByText('viết khi đang xem chỗ khác').waitFor();
  expect('the answer is whole after looking at another chat', (await page.getByText('từ thứ 0 trong câu').count()) === 1);
  await page.getByRole('button', { name: 'Dừng trả lời' }).click();
  await sendEvent(page, 'chat.changed', { session, seq, state: 'stopped', code: '', kept: false });
  await page.getByText('Câu trả lời đã dừng giữa chừng').waitFor();
  expect('stopping gives the send button back and keeps the focus in the field', (await page.getByRole('button', { name: 'Gửi (Enter)' }).count()) === 1 && (await field.evaluate((e) => e === document.activeElement)));
  await page.getByRole('button', { name: 'Trả lời lại' }).click();
  await page.getByRole('button', { name: 'Dừng trả lời' }).waitFor();
  n = 0;
  await say({ text: 'Lần hai' });
  await page.getByText('Lần hai').waitFor();
  expect('a new try starts with an empty answer', (await page.getByText('Đã viết tới đây').count()) === 0);

  const more = page.getByRole('button', { name: 'Thêm lựa chọn cho Tóm tắt biên bản' });
  await more.focus();
  for (const key of ['Enter', 'Enter']) await page.keyboard.press(key);
  await page.getByRole('textbox', { name: 'Tên mới' }).waitFor();
  await page.keyboard.type('Biên bản tháng 12');
  await page.keyboard.press('Enter');
  await recent('Biên bản tháng 12').waitFor();
  expect('a chat is renamed with the keyboard', go.state.chats.sessions.some(({ title }) => title === 'Biên bản tháng 12'));
  expect(`nothing is loaded from the network (${outside.length})`, outside.length === 0);
  await page.close();
  await checkMessageBox(browser, address, expect);
  return faults;
}
