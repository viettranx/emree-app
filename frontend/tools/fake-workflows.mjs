// Workflows for the fake Go side: the real built-in graphs and the real kinds of nodes, with runs and results that are made up.
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { assistantCalls } from './fake-assistant.mjs';
import { withMain } from './fake-reports.mjs';
import { editPack, pack } from './fake-pictures.mjs';
import { photo as takenPhoto } from './fake-photos.mjs';

const read = (path) => JSON.parse(readFileSync(join(import.meta.dirname, path), 'utf8'));
const READY = '../../internal/flow/nodes/ready';
const GROUPS = ['Văn phòng', 'Bảng tính', 'Nội dung và marketing'];
export const MANIFESTS = read('fake-manifests.json');
export const MEETING = read(`${READY}/meeting-minutes.json`);
export const TO_TABLE = read(`${READY}/documents-to-table.json`);
const TRANSLATE = read(`${READY}/translate-documents.json`);
/** All that come with the app. */
export const ALL_READY = readdirSync(join(import.meta.dirname, READY)).filter((name) => name.endsWith('.json')).map((name) => read(`${READY}/${name}`)).sort((a, b) => GROUPS.indexOf(a.group) - GROUPS.indexOf(b.group));
const BUILT_IN = ALL_READY.map(({ id }) => id);

const kindOf = (type) => MANIFESTS.find((one) => one.type === type.split('@')[0]);
const AT = '2026-12-22T09:14:00+07:00';
const LONG = 'Tổng hợp báo giá thiết bị nhà kho Bình Dương giai đoạn hai của bảy nhà cung cấp rồi soạn thư trả lời';

/** A workflow of the person: a copy of a built-in one with a group, a note, a node that is off, and one that is unknown. */
export const mine = (more = {}) => ({
  ...MEETING, id: 'mine', base: 'meeting-minutes', rev: 4, name: 'Biên bản họp giao ban',
  nodes: MEETING.nodes.map((node) => (node.id === 'changes' ? { ...node, disabled: 'off' } : node)),
  groups: [{ title: 'Rút ý từ cuộc họp', nodes: ['sum', 'facts'], color: 'accent' }],
  notes: [{ pos: [300, 330], size: [220, 110], text: 'Nhớ điền tên người họp để app viết đúng.' }],
  ...more,
});

const ENDINGS = { 'in.media': ['.mp3', '.m4a', '.wav', '.mp4', '.mov'], 'in.files': ['.docx', '.pdf', '.xlsx', '.txt', '.md'], 'in.file': ['.xlsx', '.xls', '.csv'], 'in.image': ['.jpg', '.jpeg', '.png', '.webp'], 'in.images': ['.jpg', '.jpeg', '.png', '.webp'] };
const reportOf = ({ edges }, { id }) => (edges.includes(`${id}.f>read.f`) && edges.includes('read.b>sum.b') ? { report: 'sum', table: 0 } : edges.includes(`${id}.f>read2.f`) && edges.includes('read2.b>sum.b2') ? { report: 'sum', table: 1 } : { report: '', table: 0 });
function viewOf(graph, state) {
  const settingsOf = (node) => ({ ...Object.fromEntries((kindOf(node.type)?.settings ?? []).filter((one) => one.default !== undefined).map((one) => [one.id, one.default])), ...node.params });
  const nodes = (what) => graph.nodes.filter((node) => kindOf(node.type)?.can[what]);
  return {
    source: BUILT_IN.includes(graph.id) ? 'builtin' : graph.id === 'imported' ? 'imported' : 'mine',
    graph,
    form: nodes('form').map((node) => ({ node: node.id, type: node.type, settings: settingsOf(node), endings: ENDINGS[node.type.split('@')[0]] ?? [], many: /^in\.(files|images)/.test(node.type), max_size: 2_147_483_648, ...reportOf(graph, node) })),
    results: nodes('result').map((node) => ({ node: node.id, name: settingsOf(node).name })),
    problems: state.workflows.problems[graph.id] ?? [],
    pinned: state.workflows.pinned,
  };
}

const done = (graph, states = {}) => graph.nodes.filter((node) => !node.disabled).map((node) => ({ node: node.id, state: 'done', done: 1, failed: 0, ...states[node.id] }));
export const run = (id, workflow, state, more = {}) => ({ id, workflow, rev: 1, state, progress: state === 'done' ? 1 : 0.4, created_at: AT, ...(state !== 'running' && state !== 'queued' && { finished_at: '2026-12-22T09:21:30+07:00' }), options: { form: {} }, nodes: done(MEETING), errors: [], ...more });
const waiting = (...ids) => Object.fromEntries(ids.map((id) => [id, { state: 'waiting', done: 0 }]));
const LATER = waiting('sum', 'facts', 'form', 'file', 'minutes', 'script', 'said', 'changes');
export const RUNS = {
  done: run('done', 'meeting-minutes', 'done'),
  running: run('running', 'meeting-minutes', 'running', { nodes: done(MEETING, { ...LATER, media: { state: 'cached' }, fix: { state: 'running', done: 12, items: 40 } }) }),
  asking: run('asking', 'mine', 'waiting_confirm', { nodes: done(mine(), { ...LATER, fix: { state: 'asking' } }), finished_at: undefined }),
  partial: run('partial', 'documents-to-table', 'done', {
    code: 'partial', nodes: done(TO_TABLE, { read: { items: 7, done: 6, failed: 1 }, facts: { items: 7, done: 6, failed: 1 } }),
    errors: [{ node: 'read', item: 3, attempts: 2, code: 'file_locked', message_vi: 'Tệp “hop-dong-khoa.pdf” có mật khẩu nên app không đọc được. Bạn bỏ mật khẩu rồi thử lại nhé.' }],
  }),
  failed: run('failed', 'meeting-minutes', 'failed', {
    code: 'no_model', message_vi: 'Chưa có mô hình nghe tiếng nói. Bạn tải một mô hình ở trang “Mô hình” rồi chạy tiếp.',
    nodes: done(MEETING, { ...Object.fromEntries(['fix', 'sum', 'facts', 'form', 'file', 'minutes', 'script', 'said', 'changes'].map((id) => [id, { state: 'skipped', done: 0 }])), write: { state: 'failed', done: 0, failed: 1 } }),
    errors: [{ node: 'write', item: 0, attempts: 1, code: 'no_model', message_vi: 'Chưa có mô hình nghe tiếng nói. Bạn tải một mô hình ở trang “Mô hình” rồi chạy tiếp.' }],
  }),
  noFFmpeg: run('no-ffmpeg', 'meeting-minutes', 'failed', { code: 'sound_no_decoder', message_vi: 'Máy chưa đọc được loại tệp này. App cần tải thêm FFmpeg, chỉ tải một lần.', nodes: done(MEETING, { ...Object.fromEntries(['fix', 'sum', 'facts', 'form', 'file', 'minutes', 'script', 'said', 'changes'].map((id) => [id, { state: 'skipped', done: 0 }])), write: { state: 'failed', done: 0, failed: 1 } }) }),
  interrupted: run('interrupted', 'meeting-minutes', 'interrupted', { nodes: done(MEETING, LATER) }),
  cancelled: run('cancelled', 'meeting-minutes', 'cancelled', { nodes: done(MEETING, LATER) }),
};

// Pictures and clips that the real models made.
export const OUTFITS = read(`${READY}/outfit-clips.json`);
export const NEEDS = ['fashion', 'image_gen', 'image_edit'].map((need) => ({ need, fits: true, pack: need === 'image_gen' ? pack() : editPack() }));
const photo = (id, name, mark) => ({ kind: 'image', data: { id: `${id}.jpg`, name, size: 214_000, ...(mark && { mark }) } });
const photos = (...items) => ({ kind: '', list: true, items });
const NAMES = ['Áo sơ mi trắng, quần xanh.jpg', 'Đầm xanh đen.jpg', 'Áo khoác bò, chân váy vàng.jpg'];
const LOOKS = NAMES.map((name, i) => photo(`shop-look${i}`, name, true));
const CLIPS = [0, 2].map((i) => ({ kind: 'video', data: { id: `shop-clip${i}.mp4`, name: NAMES[i].replace('.jpg', '.mp4'), size: 1_320_000 } }));
const TAKEN = { model: { i: photo('shop-face', 'nguoi-mau.jpg') }, outfits: { i: photos(...NAMES.map((name, i) => photo(`shop-outfit${i}`, name))) }, place: { i: photo('shop-place0', 'quan-ca-phe.jpg') } };
export const SHOP = Object.values(TAKEN).flatMap(({ i }) => i.items ?? [i]).map(({ data }) => data);
export const outfitRun = (state, nodes, more = {}) => run('outfits', 'outfit-clips', state, { nodes: done(OUTFITS, { ...waiting('dress', 'check', 'film', 'pictures', 'clips'), ...nodes }), ...more });
export const OUTFIT_OUTPUTS = { ...TAKEN, dress: { o: photos(...LOOKS) }, check: { o: photos(LOOKS[0], LOOKS[2]) }, pictures: { result: photos(LOOKS[0], LOOKS[2]) }, film: { v: photos(...CLIPS) }, clips: { result: photos(...CLIPS) } };
export const firstOf = (node, port, n) => ({ ...OUTFIT_OUTPUTS, [node]: { [port]: photos(...OUTFIT_OUTPUTS[node][port].items.slice(0, n)) } });
export const PICK = { run: 'outfits', node: 'check', item: 0, question: 'Bạn chọn ảnh nào để quay clip?', value: photos(...LOOKS), editable: false };

const text = (data) => ({ kind: 'text', data });
const file = (name, size = 48_200) => ({ kind: 'file', data: { id: name, name, size } });
const MINUTES = 'Ngày lập: 22/12/2026\n\n## Tóm tắt\n\nCuộc họp bàn việc giao hàng tuần qua, nhân sự kho phía Nam và báo giá cho khách mới. Mọi người thống nhất chia ca trong tuần này.\n\n## Quyết định\n\n- Gửi báo giá cho khách vào thứ Sáu\n- Kho phía Nam nhận thêm **hai người**\n\n## Điểm còn mở\n\n- Có đổi đơn vị giao hàng ở quận Gò Vấp không?\n\n## Việc cần làm\n\n<img src="https://example.org/a.png" onerror="alert(1)">';
const TASKS = { kind: 'table', data: { columns: ['Việc', 'Người làm', 'Hạn'], rows: [['Gửi báo giá cho khách', 'Minh', 'thứ Sáu'], ['Xếp lại ca cho kho phía Nam', 'Hoa', 'thứ Ba tuần sau'], ['Hỏi lại ba đơn giao trễ ở quận Gò Vấp và báo cho cả nhóm', '', '']] } };
const SCRIPT = { kind: 'transcript', data: { lines: [
  { start_ms: 12_000, end_ms: 15_000, text: 'Chào mọi người, mình bắt đầu họp giao ban nhé.' },
  { start_ms: 65_000, end_ms: 70_000, text: 'Tuần rồi mình giao được chín mươi đơn, trễ ba đơn ở quận Gò Vấp.', heard: 'Tuần rồi mình giao được chín mươi đơn, trễ ba đơn ở quận gò vấp.' },
  { start_ms: 129_000, end_ms: 133_000, text: 'đơn hàng của anh minh anh ninh gì đó', doubt: 'unsure' },
  { start_ms: 3_801_000, end_ms: 3_804_000, text: 'Vậy chốt thứ Sáu gửi báo giá cho khách.' },
] } };
const CHANGES = { kind: 'table', data: { columns: ['Lúc', 'Nghe được', 'Sửa thành'], rows: [['01:05', 'quận gò vấp', 'quận Gò Vấp'], ['14:22', 'chị hoa', 'chị Hoa']] } };
const BILLS = { kind: 'table', data: { columns: ['Loại giấy tờ', 'Số', 'Ngày', 'Bên bán', 'Bên mua', 'Nội dung', 'Tổng tiền'], rows: Array.from({ length: 60 }, (_, i) => ['Hoá đơn', `HD-${1200 + i}`, '2026-12-05', 'Công ty Thiết bị Minh Long', 'Công ty Xây lắp Phương Nam', 'Mua kệ sắt và xe đẩy cho nhà kho', 12_450_000 + i * 310_000]) } };
const OUTPUTS = {
  write: { t: SCRIPT }, fix: { o: SCRIPT, c: CHANGES },
  sum: { o: text('Cuộc họp bàn việc giao hàng tuần qua và nhân sự kho phía Nam.') },
  facts: { d: { kind: 'json', data: { 'Việc cần làm': [{ Việc: 'Gửi báo giá', 'Người làm': 'Minh', Hạn: 'thứ Sáu' }], 'Quyết định': [{ 'Nội dung': 'Chia ca trong tuần này' }], 'Điểm còn mở': [] } }, r: TASKS },
  form: { t: text(MINUTES) }, file: { f: file('Biên bản Cuộc họp.md') }, minutes: { result: file('Biên bản Cuộc họp.md') },
  script: { f: file('Bản chép lời Cuộc họp.md', 182_000) }, said: { result: file('Bản chép lời Cuộc họp.md', 182_000) }, changes: { result: CHANGES },
  list: { b: BILLS }, excel: { f: file('Bảng giấy tờ.xlsx') }, show: { result: file('Bảng giấy tờ.xlsx') },
};
export const QUESTION = { run: 'asking', node: 'fix', item: 0, question: 'Bạn xem bản tóm tắt đã đúng ý chưa?', value: text('Cuộc họp bàn việc giao hàng tuần qua và nhân sự kho phía Nam.\n\nMọi người thống nhất chia ca trong tuần này.'), editable: true, check: ['Tên người đã đúng', 'Hạn đã đúng'], fields: [{ id: 'who', title: 'Người duyệt', kind: 'text', required: true }], late: 'use', due_at: '2026-12-23T18:00:00+07:00', type: 'ask', asked_at: AT };

export const fakeWorkflows = (more = {}) => ({
  graphs: [MEETING, TO_TABLE, TRANSLATE, mine()],
  runs: [],
  questions: [],
  problems: {}, // workflow -> problems
  pinned: [],
  startProblems: [], // what Start finds wrong with the form
  picked: null, // files the dialog gives; null: one that fits
  imported: { ...TO_TABLE, id: 'imported', name: LONG }, // null: the person cancelled
  outputs: OUTPUTS,
  answers: [], // what the person said
  needs: NEEDS,
  saves: 0,
  asked: [], // what the assistant was asked
  stopped: [], // its answers that were stopped
  ...more,
});

export function workflowCalls(state) {
  const all = state.workflows;
  const find = (id) => all.graphs.find((one) => one.id === id);
  const runOf = (id) => all.runs.find((one) => one.id === id);
  const add = (graph) => (all.graphs.push(graph), viewOf(graph, state));
  const move = (id, to) => ((all.runs = all.runs.map((one) => (one.id === id ? { ...one, state: to } : one))), true);
  const info = (graph) => ({ id: graph.id, source: viewOf(graph, state).source, name: graph.name, about: graph.about ?? '', icon: graph.icon ?? '', group: graph.group ?? '', base: BUILT_IN.includes(graph.id) ? '' : graph.base ?? '', types: [...new Set(graph.nodes.map((node) => node.type.split('@')[0]))], nodes: graph.nodes.length, takes: named(graph, /^in\./), gives: named(graph, /^out\./), rev: graph.rev, created_at: AT, updated_at: AT });
  const named = (graph, kind) => graph.nodes.filter((one) => kind.test(one.type)).map((one) => one.params?.name || one.title || '');
  let made = 0;
  return {
    ...assistantCalls(state),
    'WorkflowService.ListNodes': () => MANIFESTS,
    'WorkflowService.List': () => all.graphs.map(info),
    'WorkflowService.Get': (id) => viewOf(find(id), state),
    'WorkflowService.Columns': (_id, _report, files) => (files.file ? withMain(state.reports.picked) : null),
    'WorkflowService.Create': (name) => add({ format: 1, id: `made-${++made}`, rev: 1, name, nodes: [], edges: [] }),
    'WorkflowService.Copy': (id, name) => add({ ...find(id), id: `made-${++made}`, rev: 1, name }),
    'WorkflowService.Save': (graph) => {
      const next = { ...graph, rev: graph.rev + 1 };
      all.saves++;
      all.graphs = all.graphs.map((one) => (one.id === graph.id ? next : one));
      return viewOf(next, state);
    },
    'WorkflowService.Delete': (id) => ((all.graphs = all.graphs.filter((one) => one.id !== id)), true),
    'WorkflowService.Restore': (id) => {
      const { name, base } = find(id);
      const back = { ...find(base), id, name, base, rev: find(id).rev + 1 };
      all.graphs = all.graphs.map((one) => (one.id === id ? back : one));
      return viewOf(back, state);
    },
    'WorkflowService.Export': () => 'Biên bản cuộc họp.json',
    'WorkflowService.Import': () => all.imported && add(all.imported),
    'WorkflowService.PickFiles': (id, node) => all.picked ?? [find(id).nodes.find((one) => one.id === node).type.startsWith('in.media') ? { id: 'f1', name: 'hop-giao-ban-thu-hai.m4a', size: 41_000_000 } : { id: 'f1', name: 'hoa-don-thang-12.pdf', size: 210_000 }],
    'WorkflowService.PictureNeeds': () => all.needs,
    'WorkflowService.Picture': ({ id }) => takenPhoto(id, 'image/jpeg'),
    'WorkflowService.Clip': ({ id }) => takenPhoto(id, 'video/mp4'),
    'WorkflowService.Thumb': ({ id }) => id.startsWith('shop-') ? takenPhoto(id, 'image/jpeg') : `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 100"><rect width="80" height="100" fill="#8a7a66"/><rect x="10" y="8" width="60" height="84" fill="#f4f1ea" transform="rotate(${id === 'a1' ? -4 : 5} 40 50)"/></svg>`)}`,
    'WorkflowService.ForgetFile': () => true,
    'WorkflowService.Runs': (id) => all.runs.filter((one) => one.workflow === id),
    'WorkflowService.View': (id) => runOf(id) ?? null,
    'WorkflowService.Outputs': (_run, node) => all.outputs[node] ?? {},
    'WorkflowService.Questions': (id) => all.questions.filter((one) => !id || one.run === id),
    'WorkflowService.Start': (id, options) => {
      if (all.startProblems.length) return { run: '', problems: all.startProblems };
      all.runs = [{ ...RUNS.running, id: `run-${++made}`, workflow: id, options, nodes: find(id).nodes.map((node) => ({ node: node.id, state: 'waiting', done: 0, failed: 0 })), progress: 0 }, ...all.runs];
      return { run: `run-${made}`, problems: [] };
    },
    'WorkflowService.Cancel': (id) => move(id, 'cancelled'),
    'WorkflowService.Resume': (id) => move(id, 'running'),
    'WorkflowService.DeleteRun': (id) => ((all.runs = all.runs.filter((one) => one.id !== id)), true),
    'WorkflowService.Answer': (id, node, item, reply) => {
      all.answers.push(reply);
      all.questions = all.questions.filter((one) => one.run !== id || one.node !== node || one.item !== item);
      return true;
    },
    'WorkflowService.Pin': (_run, node) => !!all.pinned.push(node),
    'WorkflowService.Unpin': (_id, node) => ((all.pinned = all.pinned.filter((one) => one !== node)), true),
    'WorkflowService.SaveResult': () => ['Biên bản Cuộc họp.md'],
  };
}
