// The states of the models page for check-screens.mjs: name, what differs on the Go side, how to get there.
import { modelsView, partly } from './fake-models.mjs';

const GiB = 1024 ** 3;
const SEA = 'sea-lion-v5-9b-q4';
const HY = 'hy-mt3-7b-q4';
const EARS = 'whisper-large-v3-q8';
const open = async (page) => {
  await page.getByRole('button', { name: 'Mô hình', exact: true }).click();
  await page.getByRole('region', { name: 'Máy của bạn' }).waitFor();
};
const card = (page, name) => page.getByRole('article', { name, exact: true }).first();
const down = async (page, name) => {
  await open(page);
  await card(page, name).scrollIntoViewIfNeeded();
};
const loading = (state, more = {}) => ({ id: SEA, bytes_done: 2_813_000_000, bytes_total: 6_698_258_368, speed: 11_200_000, state, ...more });
const download = (state, more) => ({ models: modelsView({ changes: { [SEA]: { download: loading(state, more) } } }) });
const mine = { installed: true, used_for: ['chat'] };
const codes = ['offline', 'no_network', 'server_busy', 'not_found', 'source_refused', 'disk_full', 'hash_mismatch', 'folder_missing', 'cannot_write', 'not_in_catalogue'];

export const MODEL_VIEWS = [
  ['models', {}, open],
  ['models-end', {}, (page) => down(page, 'Hy-MT3 1.8B')],
  ['models-speech', {}, (page) => down(page, 'Whisper Large v3')],
  ['models-speech-running', { models: modelsView({ changes: { [EARS]: { download: loading('running', { id: EARS, bytes_done: 620_000_000, bytes_total: 1_668_741_440 }) } } }) }, (page) => down(page, 'Whisper Large v3')],
  ['models-speech-used', { models: modelsView({ changes: { [EARS]: { installed: true, used_for: ['speech'] } } }) }, (page) => down(page, 'Whisper Large v3')],
  ['models-speech-voice', { models: modelsView({ changes: { 'tinyasr-vi-en-q4': { installed: true, hears: true }, [EARS]: { installed: true, used_for: ['speech'] } } }) }, (page) => down(page, 'TinyASR')],
  ['models-speech-office', { os: 'windows', models: modelsView({ machine: 'office', usable: 3.4 * GiB, slow: true, best: ['hy-mt3-1.8b-q4', 'tinyasr-vi-en-q4'] }) }, (page) => down(page, 'TinyASR')],
  ['models-reader', {}, (page) => down(page, 'PaddleOCR-VL 1.8')],
  ['models-reader-used', { models: modelsView({ changes: { 'paddleocr-vl-1.8': { installed: true, used_for: ['ocr'] } } }) }, (page) => down(page, 'PaddleOCR-VL 1.8')],
  ['models-own-engine', { models: modelsView({ machine: 'rtx5090', usable: 30 * 1024 ** 3, best: ['gemma-4-26b-a4b-q4'], fast: true, changes: { 'gemma-4-26b-a4b-basalt': { installed: true, broken: true } } }) }, async (page) => {
    await page.getByRole('button', { name: 'Mô hình', exact: true }).click();
    await page.getByRole('article', { name: /Gemma 4 26B/ }).first().getByRole('button', { name: 'Nâng cao' }).click();
  }],
  ['models-partly-in-ram', { os: 'windows', models: modelsView({ machine: 'rtx5070', usable: 11 * GiB, best: ['gemma-4-12b-q4'], changes: { 'qwen4-35b-a3b-q4': { fit: partly('qwen4-35b-a3b-q4', 10.3 * GiB, 10.8 * GiB, 11 * GiB) } } }) }, async (page) => {
    await down(page, 'Qwen4 35B');
    await card(page, 'Qwen4 35B').getByRole('button', { name: 'Nâng cao' }).click();
    await card(page, 'Qwen4 35B').getByRole('img').first().hover();
  }],
  ['models-loading', { never: ['ModelsService.GetModels'] }, (page) => page.getByRole('button', { name: 'Mô hình', exact: true }).click()],
  ['models-failed', { refuse: { 'ModelsService.GetModels': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, (page) => page.getByRole('button', { name: 'Mô hình', exact: true }).click()],
  ['models-empty', { models: modelsView({ models: [] }) }, open],
  ['models-no-engine', { models: modelsView({ engine_ready: false }) }, open],
  ['models-nvidia', { os: 'windows', models: modelsView({ machine: 'nvidia', usable: 7 * GiB, best: ['qwen3.5-4b-q4', HY] }) }, open],
  ['models-amd', { os: 'windows', models: modelsView({ machine: 'amd', usable: 7 * GiB, best: ['qwen3.5-4b-q4', HY] }) }, open],
  ['models-office-slow', { os: 'windows', models: modelsView({ machine: 'office', usable: 3.4 * GiB, slow: true, best: ['hy-mt3-1.8b-q4'] }) }, open],
  ['models-unused-card', { os: 'windows', models: modelsView({ machine: 'unusedCard', slow: true }) }, open],
  ['models-unused-card-other', { os: 'windows', models: modelsView({ machine: 'otherCard' }) }, open],
  ['models-unknown-machine', { models: modelsView({ machine: 'unknown' }) }, open],
  ['models-locked-tooltip', {}, async (page) => {
    await down(page, 'Gemma 4 31B');
    await card(page, 'Gemma 4 31B').getByRole('img').first().hover();
  }],
  ['models-not-offered', { models: modelsView({ best: [HY], changes: Object.fromEntries([SEA, 'sea-lion-v5-9b-q6', 'sea-lion-v5-9b-q8'].map((id) => [id, { offered: false }])) }) }, async (page) => {
    await down(page, 'SEA-LION 9B');
    await card(page, 'SEA-LION 9B').getByRole('img', { name: /Đang kiểm tra/ }).first().hover();
  }],
  ['models-levels', {}, async (page) => {
    await open(page);
    await card(page, 'SEA-LION 9B').getByText('Nâng cao').click();
    await page.waitForTimeout(100);
    await page.getByText('Mức nén:').first().scrollIntoViewIfNeeded();
    await page.mouse.move(700, 400);
    await page.mouse.wheel(0, 200);
  }],
  ...['queued', 'running', 'checking', 'paused', 'importing', 'done'].map((state) => [`models-${state}`, download(state), (page) => down(page, 'SEA-LION 9B')]),
  ['models-waiting', download('waiting', { code: 'no_network' }), (page) => down(page, 'SEA-LION 9B')],
  ...codes.map((code) => [`models-failed-${code}`, download('failed', { code }), (page) => down(page, 'SEA-LION 9B')]),
  ['models-cancel', download('running'), async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Huỷ tải' }).click();
  }],
  ['models-disk-full', { refuse: { 'ModelsService.Download': 'Ổ đĩa không đủ chỗ: cần 9,7 GB, hiện còn trống 4,2 GB.' } }, async (page) => {
    await open(page);
    await page.getByRole('button', { name: /Tải về/ }).first().click();
    await page.getByRole('alert').waitFor();
  }],
  ['models-installed', { models: modelsView({ changes: { [SEA]: mine, 'qwen3.5-4b-q4': { installed: true } } }) }, (page) => down(page, 'SEA-LION 9B')],
  ['models-chosen', { models: modelsView({ changes: { [SEA]: { installed: true }, 'qwen3.5-4b-q4': { ...mine, chosen_for: ['chat'] } } }) }, (page) => down(page, 'Qwen3.5 4B')],
  ['models-chat-translates', { models: modelsView({ changes: { [SEA]: { installed: true, used_for: ['chat', 'translate'] } } }) }, (page) => down(page, 'Hy-MT3 7B')],
  ['models-chat-is-enough', { models: modelsView({ machine: 'rtx5070', best: ['gemma-4-12b-q4', 'whisper-large-v3-q8'], changes: { 'gemma-4-12b-q4': { installed: true, used_for: ['chat', 'translate'] } } }) }, async (page) => { await open(page); await page.getByText('đang làm luôn việc dịch').scrollIntoViewIfNeeded(); }],
  ['models-remove', { models: modelsView({ changes: { [SEA]: mine } }) }, async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Xoá SEA-LION 9B' }).click();
  }],
  ['models-import-running', { never: ['ModelsService.PickAndImport'] }, async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Nhập từ thư mục hoặc USB' }).click();
  }],
  ['models-imported', {}, async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Nhập từ thư mục hoặc USB' }).click();
    await page.getByText('Đã nhập xong').waitFor();
  }],
  ['models-import-busy', { refuse: { 'ModelsService.PickAndImport': { code: 'import_busy', message_vi: 'App đang nhập mô hình rồi. Bạn chờ xong rồi thử lại nhé.' } } }, async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Nhập từ thư mục hoặc USB' }).click();
    await page.getByText('App đang nhập mô hình rồi').waitFor();
  }],
  ['models-import-failed', { refuse: { 'ModelsService.PickAndImport': 'Trong thư mục này không có mô hình nào mà app nhận ra.' } }, async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Nhập từ thư mục hoặc USB' }).click();
    await page.getByText('Chưa nhập được').waitFor();
  }],
];
