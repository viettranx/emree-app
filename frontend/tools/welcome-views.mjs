// The first start and the locked chat for check-screens.mjs: name, what differs on the Go side, how to get there.
import { modelsView } from './fake-models.mjs';

const GiB = 1024 ** 3;
const BIG = 'gemma-4-26b-a4b-q4';
const MIDDLE = 'gemma-4-12b-q4';
const LIGHT = 'gemma-3-4b-q4';
const first = { settings: { 'app.welcomed': false }, models: modelsView({ best: ['gemma-4-12b-q4'] }) };
const strong = { machine: 'mac', usable: 37 * GiB, best: [BIG] };
const card = { machine: 'nvidia', usable: 11 * GiB, best: [MIDDLE] };
const weak = { machine: 'office', usable: 4.7 * GiB, slow: true, best: [LIGHT] };
const noDriver = modelsView({ ...weak, machine: 'noDriver' });
const FAST = 'gemma-4-26b-a4b-basalt';
const blackwell = modelsView({ machine: 'rtx5090', usable: 30 * GiB, best: [BIG], fast: true });
const sound = (ready, more) => ({ ffmpeg: { ready, fetching: false, size: 29_354_986, done: 0, ...more } });
const press = (page, name) => page.getByRole('button', { name, exact: true }).click();
const machine = (page) => press(page, 'Bắt đầu');
const model = async (page) => {
  await machine(page);
  await press(page, 'Tiếp tục');
};
const download = (state, more) => ({ ...first, models: modelsView({ ...card, changes: { [MIDDLE]: { download: { id: MIDDLE, bytes_done: 2_813_000_000, bytes_total: 7_150_994_912, speed: 11_200_000, state, ...more } } } }) });
const none = modelsView({ best: [MIDDLE] });
const chat = (page) => press(page, 'Trò chuyện');
const here = async () => {};

export const WELCOME_VIEWS = [
  ['welcome', first, here],
  ['welcome-more-jobs', first, (page) => press(page, 'Nhóm việc 2/2')],
  ['welcome-looking', { ...first, never: ['ModelsService.GetModels'] }, machine],
  ['welcome-look-failed', { ...first, refuse: { 'ModelsService.GetModels': 'Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.' } }, machine],
  ['welcome-machine-mac', { ...first, models: modelsView(strong) }, machine],
  ['welcome-machine-nvidia', { ...first, os: 'windows', models: modelsView(card) }, machine],
  ['welcome-machine-amd', { ...first, os: 'windows', models: modelsView({ ...card, machine: 'amd' }) }, machine],
  ['welcome-machine-weak', { ...first, os: 'windows', models: modelsView(weak) }, machine],
  ['welcome-parts-open', { ...first, ...sound(true), models: modelsView(card) }, async (page) => {
    await machine(page);
    await press(page, 'Máy đã có đủ những gì app cần');
  }],
  ['welcome-parts-sound-coming', { ...first, ...sound(false, { fetching: true, done: 12_000_000 }), models: modelsView(card) }, machine],
  ['welcome-parts-sound-failed', { ...first, ...sound(false), refuse: { 'FFmpegService.Fetch': 'App chưa tải được FFmpeg. Bạn kiểm tra mạng rồi thử lại nhé.' }, models: modelsView(card) }, async (page) => {
    await machine(page);
    await press(page, 'Tải 29,4 MB');
  }],
  ['welcome-parts-engine', { ...first, ...sound(true), models: modelsView({ ...card, engine_ready: false }) }, machine],
  ['welcome-driver-missing', { ...first, ...sound(false), models: noDriver }, machine],
  ['welcome-driver-old', { ...first, ...sound(true), models: modelsView({ ...weak, machine: 'oldDriver' }) }, async (page) => {
    await machine(page);
    await press(page, 'Nâng cao');
  }],
  ['welcome-driver-by-hand', { ...first, ...sound(true), models: noDriver, driver: { state: '', can_install: false, least: 580 } }, machine],
  ['welcome-driver-ask', { ...first, ...sound(true), models: noDriver }, async (page) => {
    await machine(page);
    await press(page, 'Cài driver');
  }],
  ...['installing', 'restart', 'failed'].map((state) => [`welcome-driver-${state}`, { ...first, ...sound(true), models: noDriver, driver: { state, can_install: true, least: 580 } }, machine]),
  ['welcome-fast', { ...first, ...sound(true), models: blackwell }, machine],
  ['welcome-fast-on', { ...first, ...sound(true), models: blackwell }, async (page) => {
    await machine(page);
    await press(page, 'Dùng Basalt');
    await press(page, 'Nâng cao');
  }],
  ['welcome-fast-model', { ...first, ...sound(true), models: blackwell }, async (page) => {
    await machine(page);
    await press(page, 'Dùng Basalt');
    await press(page, 'Tiếp tục');
  }],
  ['welcome-fast-failed', { ...first, models: modelsView({ machine: 'rtx5090', usable: 30 * GiB, best: [BIG], fast: true, changes: { [FAST]: { installed: true, broken: true }, [BIG]: { download: { id: BIG, bytes_done: 2_813_000_000, bytes_total: 15_634_191_744, speed: 11_200_000, state: 'running' } } } }) }, here],
  ['welcome-model-strong', { ...first, models: modelsView(strong) }, model],
  ['welcome-model-card', { ...first, os: 'windows', models: modelsView(card) }, model],
  ['welcome-model-weak', { ...first, os: 'windows', models: modelsView(weak) }, model],
  ['welcome-model-none', { ...first, models: modelsView({ usable: GiB, best: [] }) }, model],
  ['welcome-model-all', { ...first, models: modelsView(card) }, async (page) => {
    await model(page);
    await page.getByRole('button', { name: /Xem đủ/ }).click();
  }],
  ['welcome-model-no-room', { ...first, models: { ...modelsView(card), machine: { ...modelsView(card).machine, disk_free: 3_100_000_000 } } }, model],
  ...['queued', 'running', 'checking', 'paused'].map((state) => [`welcome-${state}`, download(state), here]),
  ['welcome-waiting', download('waiting', { code: 'no_network' }), here],
  ['welcome-failed', download('failed', { code: 'hash_mismatch' }), here],
  ['welcome-ready', { ...first, models: modelsView({ ...card, changes: { [MIDDLE]: { installed: true, used_for: ['chat'] } } }) }, here],
  ['welcome-ready-no-engine', { ...first, models: modelsView({ ...card, engine_ready: false, changes: { [MIDDLE]: { installed: true, used_for: ['chat'] } } }) }, here],
  ['start-no-model', { models: none }, here],
  ['chat-locked-model', { models: none }, chat],
  ['chat-locked-engine', { models: modelsView({ engine_ready: false, changes: { [MIDDLE]: { installed: true, used_for: ['chat'] } } }) }, chat],
];
