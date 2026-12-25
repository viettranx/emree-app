// What the assistant beside the canvas answers in the picture check: whole answers, as the event workflow.assist brings them.
import { sendEvent } from './fake-chats.mjs';

const step = (n, tool, name = '', to = '', state = 'done') => ({ n, tool, state, name, to });
const setting = (id, title_vi, before, after) => ({ setting: id, title_vi, before, after });
const change = (kind, node, name, settings = [], wired = false) => ({ kind, node, name, settings, wired });
const without = (graph, gone) => ({ ...graph, nodes: graph.nodes.filter(({ id }) => !gone.includes(id)), edges: graph.edges.filter((edge) => !gone.some((id) => edge.startsWith(`${id}.`) || edge.includes(`>${id}.`))) });
const LOOKED = { state: 'done', text: '' };
const EXTRA = 'Ghi rõ ai làm việc gì và hạn khi nào. Người nào không được nhắc tên thì để trống, đừng đoán. Việc nào đã xong trong cuộc họp thì không cần ghi lại, chỉ ghi những việc còn phải làm sau cuộc họp này. Số tiền và ngày tháng giữ đúng như trong bản chép lời.';

/** Adds an English version behind the minutes. */
export function english(graph, model = 'gemma-4-e2b-q4') {
  const draft = {
    ...graph,
    nodes: [
      ...graph.nodes.map((node) => (node.id === 'minutes' ? { ...node, title: 'Biên bản tiếng Việt' } : node.id === 'facts' ? { ...node, params: { ...node.params, extra: [{ text: EXTRA }] } } : node)),
      { id: 'translate_1', type: 'doc.translate@1', title: 'Dịch sang tiếng Anh', params: { target: 'en', terms: [{ from: 'nghiệm thu', to: 'acceptance' }] }, pos: [1500, 290] },
      { id: 'write_1', type: 'doc.write@1', title: 'Ghi biên bản tiếng Anh', params: { title: [{ text: 'Minutes ' }, { var: 'v_name', label: 'Tên cuộc họp' }] }, pos: [1800, 290] },
      { id: 'show_1', type: 'out.show@1', title: 'Biên bản tiếng Anh', params: { name: 'Biên bản tiếng Anh' }, pos: [2100, 290] },
    ],
    edges: [...graph.edges, 'form.t>translate_1.t', 'translate_1.o>write_1.t', 'write_1.f>show_1.v'],
  };
  const changes = [
    change('add', 'translate_1', 'Dịch sang tiếng Anh', [setting('target', 'Dịch sang', null, 'en'), setting('terms', 'Từ riêng phải dịch đúng', null, [{ from: 'nghiệm thu', to: 'acceptance' }])]),
    change('add', 'write_1', 'Ghi biên bản tiếng Anh', [setting('title', 'Tiêu đề', null, [{ text: 'Minutes ' }, { var: 'v_name', label: 'Tên cuộc họp' }])]),
    change('add', 'show_1', 'Biên bản tiếng Anh', [setting('name', 'Tên hiện', null, 'Biên bản tiếng Anh')]),
    change('change', 'minutes', 'Biên bản tiếng Việt', [setting('title', 'Tên ô', null, 'Biên bản tiếng Việt')]),
    change('change', 'facts', 'Rút quyết định và việc cần làm', [setting('extra', 'Dặn thêm', graph.nodes.find(({ id }) => id === 'facts')?.params?.extra ?? null, [{ text: EXTRA }])]),
  ];
  return {
    ...LOOKED, draft, changes, model,
    text: 'Tôi thêm bước dịch ngay sau khi điền mẫu, nên bản tiếng Anh có đúng nội dung của bản tiếng Việt.',
    steps: [step(1, 'find', 'dịch'), step(2, 'add', 'Dịch sang tiếng Anh'), step(3, 'connect', 'Mẫu biên bản', 'Ghi biên bản', 'failed'), step(4, 'connect', 'Mẫu biên bản', 'Dịch sang tiếng Anh'), step(5, 'add', 'Ghi biên bản tiếng Anh'), step(6, 'change', 'Biên bản tiếng Việt'), step(7, 'check')],
  };
}

export function englishHalfway(graph) {
  const { draft } = english(graph);
  const half = without(draft, ['write_1', 'show_1']);
  return { state: 'working', draft: { ...half, nodes: half.nodes.map((node) => graph.nodes.find(({ id }) => id === node.id) ?? node) }, steps: [step(1, 'find', 'dịch'), step(2, 'add', 'Dịch sang tiếng Anh'), step(3, 'connect', 'Mẫu biên bản', 'Dịch sang tiếng Anh', 'running')] };
}

export function shorter(graph) {
  const draft = without(graph, ['fix', 'changes']);
  return {
    ...LOOKED, draft: { ...draft, edges: [...draft.edges, 'write.t>sum.t', 'write.t>facts.t', 'write.t>script.t'] },
    changes: [change('remove', 'fix', 'Soát lại chữ'), change('remove', 'changes', 'Các chỗ đã soát')],
    text: 'Bước **Soát lại chữ** có thể bỏ. Đổi lại, từ nghe nhầm và tên riêng sai sẽ đi thẳng vào biên bản.',
    steps: [step(1, 'remove', 'Soát lại chữ'), step(2, 'check')],
  };
}

export const broken = (graph) => ({ ...graph, edges: graph.edges.filter((edge) => edge !== 'media.f>write.a') });
export const NO_WIRE = { code: 'port_required', node: 'write', port: 'a', message_vi: 'Ô “Chép lời” chưa có “Tiếng hoặc video”. Bạn nối một ô vào đó nhé.' };
export const NO_PLACE = { code: 'setting_required', node: 'minutes', port: 'folder', message_vi: 'Bạn chưa chọn thư mục để lưu biên bản.' };
export const repair = (graph) => ({
  ...LOOKED, draft: { ...graph, edges: [...graph.edges, 'media.f>write.a'] }, problems: [NO_PLACE],
  changes: [change('change', 'write', 'Chép lời', [], true)],
  text: 'Có hai chỗ. Một chỗ tôi sửa được, một chỗ cần bạn chọn vì tôi không tự chọn thư mục trên máy bạn.',
  steps: [step(1, 'check'), step(2, 'connect', 'Ghi âm hoặc video', 'Chép lời'), step(3, 'check')],
});

export const bills = (from) => (graph) => ({
  ...LOOKED, draft: { ...from, id: graph.id, rev: graph.rev, name: 'Hoá đơn thành bảng Excel' },
  changes: [change('rename', '', 'Hoá đơn thành bảng Excel', []), ...from.nodes.map((node) => change('add', node.id, node.title ?? 'Ô mới'))],
  text: 'Bạn chọn nhiều hoá đơn cùng lúc, mỗi tờ thành một dòng trong bảng. Tờ nào thiếu thông tin thì ô đó để trống.',
  steps: [step(1, 'start_from', 'Nhiều giấy tờ thành một bảng'), step(2, 'rename', 'Hoá đơn thành bảng Excel'), step(3, 'check')],
});

export const EXPLAINED = { ...LOOKED, text: 'Nó nghe một tệp ghi âm cuộc họp rồi viết ra biên bản:\n\n1. **Chép lời**: nghe rồi viết lại từng câu\n2. **Soát lại chữ**: sửa từ nghe nhầm, không thêm ý\n3. **Rút quyết định và việc cần làm**: ai làm gì, hạn khi nào\n4. **Mẫu biên bản**: đặt tất cả vào một mẫu\n\nKết quả là hai tệp: bản chép lời và biên bản.' };
export const WHICH = { ...LOOKED, text: 'Bạn muốn dịch phần nào?', choices: [{ text: 'Chỉ biên bản', hint: 'Ngắn, hợp để gửi đi' }, { text: 'Cả bản chép lời', hint: 'Đầy đủ từng câu, lâu hơn nhiều' }, { text: 'Cả hai', hint: '' }] };
export const CANNOT = { ...LOOKED, text: 'App chưa có ô đăng bài lên Facebook, nên tôi không làm được phần này.\n\nTôi có thể thêm một ô viết sẵn bài đăng từ biên bản, bạn xem lại rồi tự đăng.', choices: [{ text: 'Thêm ô viết bài đăng', hint: '' }] };
export const TOO_MUCH = { state: 'failed', failure: { code: 'too_much', message_vi: 'Mô hình đang dùng đã thử 3 lần nhưng các ô chưa nối đúng. Quy trình của bạn không bị đổi gì.' }, steps: [step(1, 'find', 'dịch'), step(2, 'add', 'Dịch'), step(3, 'check', '', '', 'failed')] };
export const BROKE = { state: 'failed', failure: { code: 'engine', message_vi: 'Phần chạy mô hình vừa dừng giữa chừng. Bạn thử lại nhé.' } };

/** Sends the next event of the answer to the newest question. `make`: an answer, or how to make one from the graph that was asked about. */
export async function tell(page, state, make, n = 1) {
  const { asked } = state.workflows;
  const { graph } = asked.at(-1);
  await sendEvent(page, 'workflow.assist', { id: `answer-${asked.length}`, workflow: graph.id, n, model: '', steps: [], text: '', choices: [], draft: null, changes: [], problems: [], failure: null, ...(typeof make === 'function' ? make(graph) : make) });
}

export function assistantCalls(state) {
  const all = state.workflows;
  return {
    'WorkflowService.AskAssistant': (question) => `answer-${all.asked.push(question)}`,
    'WorkflowService.StopAssistant': (id) => !!all.stopped.push(id),
    'WorkflowService.AssistantAnswer': () => null,
  };
}
