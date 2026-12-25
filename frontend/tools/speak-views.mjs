// The states of the page for reading aloud for check-screens.mjs: name, what differs on the Go side, how to get there.
import { moving } from './fake-pictures.mjs';
import { fakeSpeak, reading, voicePack } from './fake-speak.mjs';

const open = (page) => page.getByRole('button', { name: /^Đọc văn bản thành tiếng/ }).click();
const written = async (page) => { await open(page); await page.getByRole('button', { name: 'Chọn tệp' }).click(); };
const then = (name) => async (page) => { await open(page); await page.getByRole('button', { name }).first().click(); };
const with_ = (more) => ({ speak: fakeSpeak(more) });
const waiting = { state: 'waiting', ms: 0 };

export const SPEAK_VIEWS = [
  ['speak', with_(), open],
  ['speak-text', with_(), written],
  ['speak-voices', with_(), then('Đổi giọng')],
  ['speak-get', with_({ pack: voicePack({ ready: false }) }), open],
  ['speak-getting', with_({ pack: voicePack({ ready: false, download: moving(voicePack().id, voicePack().size, 3e8) }) }), open],
  ['speak-unpacking', with_({ pack: voicePack({ ready: false, unpacking: true }) }), open],
  ['speak-running', with_({ reading: reading([{ state: 'read' }, { state: 'read' }, waiting, waiting], { state: 'running' }) }), open],
  ['speak-checking', with_({ reading: reading([{}, { state: 'read' }, { state: 'read' }, { state: 'read' }], { state: 'running' }) }), open],
  ['speak-done', with_({ reading: reading() }), open],
  ['speak-doubt', with_({ reading: reading([, , { doubt: true }, { say: 'Mời quý khách ghé xem.' }]) }), open],
  ['speak-broken', with_({ reading: reading([, { state: 'failed', ms: 0 }]) }), open],
  ['speak-stopped', with_({ reading: reading([{}, waiting, waiting, waiting], { state: 'stopped' }) }), open],
  ['speak-failed', with_({ reading: reading([{}, waiting, waiting, waiting], { state: 'failed', code: 'engine' }) }), open],
  ['speak-fix', with_({ reading: reading() }), then('Sửa cách đọc')],
  ['speak-save', with_({ reading: reading() }), then('Lưu file âm thanh')],
  ['speak-another', with_({ reading: reading() }), then('Tạo bài khác')],
];
