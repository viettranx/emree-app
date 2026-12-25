// Recordings for the fake Go side: one for each state, and a text with lines to look at again.
const item = (id, name, state, more = {}) => ({ id, name, state, code: '', language: 'vi', words: [], model: 'whisper-large-v3-q8', length_ms: 2_532_000, done_ms: 0, created_at: Date.parse('2026-12-20T09:14:00+07:00'), lines: 0, doubts: 0, ...more });
const long = 'Hồ sơ nghiệm thu công trình nhà kho Bình Dương giai đoạn hai, họp lần ba ngày 12 tháng 12.m4a';

export const RECORDINGS = {
  running: item('running', 'hop-giao-ban-thu-hai.m4a', 'running', { done_ms: 1_442_000, lines: 120 }),
  loading: item('loading', 'phong-van-khach-hang.mp3', 'running'),
  queued: item('queued', 'gioi-thieu-san-pham.mp4', 'queued', { length_ms: 95_000 }),
  paused: item('paused', long, 'paused', { done_ms: 700_000, lines: 60 }),
  interrupted: item('interrupted', 'ghi-chu.wav', 'interrupted', { done_ms: 60_000, lines: 4, length_ms: 300_000 }),
  done: item('done', 'hop-giao-ban-thu-hai.m4a', 'done', { done_ms: 2_532_000, lines: 8, doubts: 3 }),
  silent: item('silent', 'im-lang.wav', 'done', { length_ms: 40_000 }),
};
export const failedRecordings = (...codes) => codes.map((code) => item(`failed-${code}`, `${code}.mp3`, 'failed', { code, done_ms: 100_000, lines: 9 }));

const SAID = [
  ['Chào mọi người, mình bắt đầu họp giao ban nhé.'],
  ['Tuần rồi mình giao được chín mươi đơn, trễ ba đơn ở quận Gò Vấp.'],
  ['Kho phía Nam còn thiếu hai người, chị Hoa báo là thứ Năm có thêm người mới vào nên từ tuần sau sẽ đủ, còn tuần này mọi người chịu khó chia ca giúp chị nhé, ai đổi được ca thì nhắn trong nhóm.'],
  ['đơn hàng của anh minh anh ninh gì đó', 'unsure'],
  ['Hãy subscribe cho kênh Ghiền Mì Gõ', 'phantom'],
  ['Vâng.', 'repeated'],
  ['', '', true],
  ['Vậy chốt thứ Sáu gửi báo giá cho khách.'],
];
const lines = SAID.map(([text, doubt = '', edited = false], i) => ({ seq: i + 1, start_ms: 12_000 + i * 471_000, end_ms: 15_000 + i * 471_000, text, doubt, edited }));

export const fakeTranscripts = (more = {}) => ({
  list: [],
  text: lines,
  picked: item('new', 'hop-giao-ban-thu-hai.m4a', 'ready'), // null: the person cancelled
  saved: 'hop-giao-ban-thu-hai.srt',
  ...more,
});

export function transcriptCalls(state) {
  const { transcripts } = state;
  const find = (id) => transcripts.list.find((one) => one.id === id);
  const move = (id, to) => ((find(id).state = to), true);
  return {
    'TranscriptService.Pick': () => transcripts.picked,
    'TranscriptService.PickAgain': () => transcripts.picked,
    'FFmpegService.Status': () => state.ffmpeg ?? { ready: false, fetching: false, size: 19_246_198, done: 0 },
    'FFmpegService.Fetch': () => true,
    'FFmpegService.Stop': () => true,
    'TranscriptService.Start': (_id, language, words) => ((transcripts.list = [{ ...transcripts.picked, state: 'queued', language, words }, ...transcripts.list]), true),
    'TranscriptService.List': () => transcripts.list,
    'TranscriptService.Get': (id) => ({ ...find(id), text: find(id).lines ? transcripts.text : [] }),
    'TranscriptService.Pause': (id) => move(id, 'paused'),
    'TranscriptService.Resume': (id) => move(id, 'queued'),
    'TranscriptService.Delete': (id) => ((transcripts.list = transcripts.list.filter((one) => one.id !== id)), true),
    'TranscriptService.Edit': (_id, seq, text) => {
      transcripts.text = transcripts.text.map((line) => (line.seq === seq ? { ...line, text, doubt: '', edited: true } : line));
      return true;
    },
    'TranscriptService.Save': () => transcripts.saved,
  };
}
