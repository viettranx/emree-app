// The states of the start and the translation page for check-screens.mjs: name, what differs on the Go side, how to get there.
import { fakeSpeak } from './fake-speak.mjs';
import { sendEvent } from './fake-chats.mjs';
import { MACHINES, modelsView } from './fake-models.mjs';
import { DOCUMENTS, failed, fakeTranslations, RESULTS, TERMS } from './fake-translate.mjs';

const SEA = 'sea-lion-v5-9b-q4';
const HY = 'hy-mt3-7b-q4';
const ready = modelsView({ changes: { [SEA]: { installed: true, used_for: ['chat'] }, [HY]: { installed: true, used_for: ['translate'] } } });
const engine = { model: HY, phase: 'starting', window: 8192, wanted: 8192, cpu_only: false, reduced: false, reason: '' };
const here = async (page) => void (await page.getByRole('main').getByText('Dịch đoạn văn').waitFor());

const text = async (page) => page.getByRole('button', { name: 'Dịch', exact: true }).first().click();
const documents = async (page) => {
  await text(page);
  await page.getByRole('radio', { name: 'Tài liệu' }).click();
};
const write = async (page) => {
  await text(page);
  await page.getByRole('textbox').fill('Dear Mr. Hung,\n\nPlease find attached our quotation for the aluminium doors, VND 24,500,000 in total.');
  await page.getByRole('main').getByRole('button', { name: 'Dịch', exact: true }).click();
  await page.getByText(/Đang chuẩn bị dịch/).waitFor();
};
const piece = (page, paragraph, words) => sendEvent(page, 'translate.text', { id: 'text', paragraph, text: words, reset: false });
const finish = async (page) => {
  await write(page);
  await piece(page, 0, 'Xin chào');
  await sendEvent(page, 'translate.text_done', { id: 'text' });
  await page.locator('[aria-label="Bản dịch"][aria-busy=false]').waitFor();
};
const refuseText = (code, message_vi) => ({ refuse: { 'TranslateService.GetText': { code, message_vi } } });
const translate = (more) => ({ models: ready, translate: fakeTranslations(more) });
const all = Object.values(DOCUMENTS);
const progress = (page) => sendEvent(page, 'translate.progress', { run: 'running', done: 14, total: 32, fraction: 0.44, problems: 2 });
const openResult = async (page) => {
  await documents(page);
  await page.getByRole('button', { name: /^Kết quả/ }).click();
  await page.getByRole('button', { name: 'Mở', exact: true }).first().waitFor();
};
const terms = async (page) => {
  await text(page);
  await page.getByRole('button', { name: /^(Sửa|Thêm từ)$/ }).click();
  await page.getByRole('dialog').waitFor();
};

export const TRANSLATE_VIEWS = [
  ['start-ready', { models: ready }, here],
  ['start-meeting', { models: ready }, async (page) => (await here(page), page.getByText('Đọc văn bản thành tiếng').scrollIntoViewIfNeeded())],
  ['start-papers', { models: ready }, async (page) => (await here(page), page.getByText('Trợ lý riêng cho từng việc').scrollIntoViewIfNeeded())],
  ['start-end', { os: 'windows', speak: fakeSpeak({ pack: null }) }, async (page) => (await here(page), page.getByText('Mô hình ghi ở đó là dự kiến').scrollIntoViewIfNeeded())],
  ['start-working', translate({ documents: all }), async (page) => (await here(page), progress(page))],
  ['start-first-loading', { never: ['ModelsService.GetModels'] }, here],
  ['start-first-downloading', { models: modelsView({ changes: { [SEA]: { download: { id: SEA, bytes_done: 2e9, bytes_total: 6.7e9, speed: 1e7, state: 'running' } } } }) }, here],
  ['start-first-none', { models: modelsView({ best: [] }) }, here],
  ['start-no-engine', { models: { ...ready, engine_ready: false } }, here],
  ['start-unused-card', { os: 'windows', models: { ...ready, machine: MACHINES.unusedCard } }, async (page) => (await here(page), page.getByRole('img', { name: /App chưa dùng được/ }).hover())],
  ['start-failed', { refuse: { 'ModelsService.GetModels': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, here],
  ['translate-text', translate(), text],
  ['translate-text-languages', translate(), async (page) => {
    await text(page);
    await page.getByRole('button', { name: /^Dịch từ/ }).click();
  }],
  ['translate-text-swap', translate(), async (page) => {
    await text(page);
    await page.getByRole('button', { name: /^Dịch từ/ }).click();
    await page.getByRole('menuitemradio', { name: 'Tiếng Việt' }).click();
  }],
  ['translate-text-waiting', translate(), write],
  ['translate-text-loading-model', translate(), async (page) => (await write(page), sendEvent(page, 'engine.state', engine))],
  ['translate-text-writing', translate(), async (page) => (await write(page), await piece(page, 0, 'Kính gửi anh Hùng,'), piece(page, 2, 'Bên em xin gửi báo giá lắp'))],
  ['translate-text-done', translate(), finish],
  ['translate-text-problems', translate({ text: { source: 'en', text: 'Kính gửi anh Hùng,\n\n[Chưa dịch được] Please find attached our quotation for the aluminium doors.', failed: RESULTS.many.failed.slice(1, 9) } }), finish],
  ['translate-text-stopped', { ...translate(), ...refuseText('stopped', 'Đã dừng.') }, finish],
  ['translate-text-same', { ...translate(), ...refuseText('language_same', 'Nội dung đã ở ngôn ngữ bạn chọn rồi.') }, finish],
  ...['no_engine', 'no_model', 'no_memory'].map((code) => [`translate-text-${code}`, { ...translate(), ...refuseText(code, '') }, finish]),
  ['translate-documents-none', translate(), documents],
  ['translate-documents-picked', translate(), async (page) => {
    await documents(page);
    await page.getByRole('button', { name: 'Chọn tệp' }).click();
    await page.getByRole('button', { name: 'Bỏ tệp này' }).waitFor();
  }],
  ['translate-documents-refused', { ...translate(), refuse: { 'TranslateService.PickDocument': 'App mới dịch được tệp Word (.docx), văn bản (.txt) và Markdown (.md).' } }, async (page) => {
    await documents(page);
    await page.getByRole('button', { name: 'Chọn tệp' }).click();
    await page.getByRole('alert').waitFor();
  }],
  ['translate-documents', translate({ documents: all }), async (page) => (await documents(page), await page.getByText('hop-dong-thue-kho.docx').waitFor(), progress(page))],
  ['translate-documents-end', translate({ documents: all }), async (page) => (await documents(page), page.getByText('thu-moi-hop.docx').scrollIntoViewIfNeeded())],
  ['translate-documents-queued-tip', translate({ documents: all }), async (page) => {
    await documents(page);
    await page.getByRole('img', { name: /Đang chờ một tài liệu/ }).hover();
  }],
  ['translate-documents-failed', translate({ documents: failed('no_model', 'no_engine', 'no_memory', 'file_damaged', 'engine') }), documents],
  ['translate-documents-failed-more', translate({ documents: failed('file_locked_or_old', 'text_encoding', 'parse_time', 'language_same', 'x') }), documents],
  ['translate-documents-cancel', translate({ documents: all }), async (page) => {
    await documents(page);
    await page.getByRole('button', { name: 'Dừng hẳn' }).first().click();
  }],
  ['translate-documents-remove', translate({ documents: all }), async (page) => {
    await documents(page);
    await page.getByRole('main').getByRole('button', { name: 'Xoá', exact: true }).first().click();
  }],
  ...Object.entries(RESULTS).map(([name, result]) => [`translate-result-${name}`, translate({ documents: [DOCUMENTS.done], result }), openResult]),
  ['translate-result-more', translate({ documents: [DOCUMENTS.done], result: RESULTS.many }), async (page) => {
    await openResult(page);
    await page.getByRole('button', { name: /Xem thêm/ }).click();
    await page.getByText(/mất kiểu chữ/).scrollIntoViewIfNeeded();
  }],
  ['translate-result-saved', translate({ documents: [DOCUMENTS.done] }), async (page) => {
    await openResult(page);
    await page.getByRole('button', { name: 'Lưu vào thư mục' }).first().click();
    await page.getByRole('status').waitFor();
  }],
  ['translate-terms-none', translate(), terms],
  ['translate-terms', translate({ terms: TERMS }), terms],
  ['translate-terms-many', translate({ terms: Array.from({ length: 40 }, (_, i) => ({ ...TERMS[i % 3], id: i + 1 })) }), terms],
];
