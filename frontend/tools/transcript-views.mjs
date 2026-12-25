// The states of the page for recordings for check-screens.mjs: name, what differs on the Go side, how to get there.
import { sendEvent } from './fake-chats.mjs';
import { modelsView } from './fake-models.mjs';
import { failedRecordings, fakeTranscripts, RECORDINGS } from './fake-transcripts.mjs';

const ready = modelsView({ changes: { 'gemma-4-e2b-q4': { installed: true, used_for: ['chat'] }, 'whisper-large-v3-q8': { installed: true, used_for: ['speech'] } } });
const open = (page) => page.getByRole('button', { name: /Gỡ băng ghi âm/ }).click();
const pick = async (page) => {
  await open(page);
  await page.getByRole('button', { name: 'Chọn tệp' }).click();
  await page.getByRole('button', { name: 'Chép lời', exact: true }).waitFor();
};
const show = async (page) => {
  await open(page);
  await page.getByRole('button', { name: /^Xem bản chép lời của/ }).first().click();
  await page.getByRole('heading', { level: 1, name: /hop-giao-ban/ }).waitFor();
};
const list = (...items) => ({ models: ready, transcripts: fakeTranscripts({ list: items }) });

const NEEDS = { 'TranscriptService.Pick': { code: 'sound_no_decoder', message_vi: 'Máy chưa đọc được loại tệp này.' } };
const needsFFmpeg = async (page) => {
  await open(page);
  await page.getByRole('button', { name: 'Chọn tệp' }).click();
  await page.getByRole('region', { name: /FFmpeg/ }).waitFor();
};

export const TRANSCRIPT_VIEWS = [
  ['transcribe', { models: ready }, open],
  ['transcribe-needs-model', {}, open],
  ['transcribe-picked', { models: ready }, pick],
  ['transcribe-reading', { models: ready, never: ['TranscriptService.Pick'] }, async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Chọn tệp' }).click();
  }],
  ['transcribe-refused', { models: ready, refuse: { 'TranscriptService.Pick': 'App không đọc được tiếng trong file này. File có thể bị hỏng, không có tiếng hoặc thuộc loại app chưa hỗ trợ.' } }, async (page) => {
    await open(page);
    await page.getByRole('button', { name: 'Chọn tệp' }).click();
    await page.getByRole('alert').waitFor();
  }],
  ['transcribe-needs-ffmpeg', { models: ready, refuse: NEEDS }, needsFFmpeg],
  ['transcribe-fetching-ffmpeg', { models: ready, refuse: NEEDS, never: ['FFmpegService.Fetch'] }, async (page) => {
    await needsFFmpeg(page);
    await page.getByRole('button', { name: /^Tải/ }).click();
    await sendEvent(page, 'ffmpeg.state', { ready: false, fetching: true, size: 19_246_198, done: 7_400_000 });
  }],
  ['transcribe-ffmpeg-failed', { models: ready, refuse: { ...NEEDS, 'FFmpegService.Fetch': 'App chưa tải được FFmpeg. Bạn kiểm tra mạng rồi thử lại nhé.' } }, async (page) => {
    await needsFFmpeg(page);
    await page.getByRole('button', { name: /^Tải/ }).click();
    await page.getByRole('alert').waitFor();
  }],
  ['transcribe-ffmpeg-ready', { models: ready, refuse: NEEDS }, async (page) => {
    await needsFFmpeg(page);
    await sendEvent(page, 'ffmpeg.state', { ready: true, fetching: false, size: 19_246_198, done: 0 });
    await page.getByRole('button', { name: 'Chép lời', exact: true }).waitFor();
  }],
  ['transcribe-list', list(...Object.values(RECORDINGS)), async (page) => {
    await open(page);
    await sendEvent(page, 'transcript.progress', { id: 'running', done_ms: 1_460_000, length_ms: 2_532_000, new: 2 });
  }],
  ['transcribe-failed', list(...failedRecordings('no_model', 'no_memory', 'engine', 'sound_gone', 'disk_full')), open],
  ['transcribe-text', list(RECORDINGS.done), show],
  ['transcribe-text-growing', list(RECORDINGS.running), show],
  ['transcribe-doubts', list(RECORDINGS.done), async (page) => {
    await show(page);
    await page.getByRole('radio', { name: /nên nghe lại/ }).click();
    await page.getByRole('img', { name: /Nghe chưa rõ/ }).hover();
  }],
  ['transcribe-edit', list(RECORDINGS.done), async (page) => {
    await show(page);
    await page.getByRole('button', { name: /Sửa câu: đơn hàng/ }).click();
  }],
  ['transcribe-save', list(RECORDINGS.done), async (page) => {
    await show(page);
    await page.getByRole('button', { name: 'Lưu bản chép lời' }).click();
  }],
];
