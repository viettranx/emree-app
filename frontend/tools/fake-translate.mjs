// Translations for the fake Go side: one document for each state, and results with little and much to look at.
const at = '2026-12-20T09:14:00+07:00';
const item = (id, name, state, more = {}) => ({ id, name, size: 1_240_000, source: 'en', target: 'vi', state, code: '', progress: 0, created_at: at, ...more });
const long = 'Hồ sơ nghiệm thu công trình nhà kho Bình Dương giai đoạn hai, bản sửa lần ba ngày 12 tháng 12.docx';

export const DOCUMENTS = {
  running: item('running', 'hop-dong-thue-kho.docx', 'running', { progress: 0.12 }),
  queued: item('queued', 'huong-dan-lap-dat.txt', 'queued', { source: '', size: 18_400 }),
  paused: item('paused', long, 'paused', { progress: 0.44 }),
  interrupted: item('interrupted', 'bao-gia-cua-nhom.md', 'interrupted', { progress: 0.71, size: 6_200 }),
  done: item('done', 'noi-quy-nha-kho.docx', 'done', { progress: 1 }),
  cancelled: item('cancelled', 'thu-moi-hop.docx', 'cancelled', { progress: 0.3 }),
};
export const failed = (...codes) => codes.map((code) => item(`failed-${code}`, `${code}.docx`, 'failed', { code, progress: 0.5 }));

const issue = (block, codes, excerpt = 'The Lessee shall pay a security deposit of VND 45,000,000 within 5 working days') => ({ block, excerpt, codes });
const file = (id, kind, name) => ({ id, kind, path: `runs/done/output/${name}`, size: 1_310_000 });
const result = (more = {}) => ({
  source: 'en', target: 'vi', segments: 32, cached: 0, resumed: 0, kept: 0, plain: [], failed: [], notes: [], simple: false, saved: [],
  artifacts: [file('a1', 'translated', 'noi-quy-nha-kho.vi.docx'), file('a2', 'bilingual', 'noi-quy-nha-kho.en-vi.docx')], ...more,
});
export const RESULTS = {
  clean: result(),
  many: result({
    failed: Array.from({ length: 140 }, (_, i) => issue(i, [['number'], ['language', 'length'], ['term'], ['']][i % 4])),
    plain: [issue(200, undefined, 'Please read the safety rules before entering'), issue(201)],
    notes: [{ code: 'part_not_translated', value: 'comments' }, { code: 'bookmarks_moved', value: '4' }, { code: 'deletions_moved', value: '2' }, { code: 'something_new' }],
  }),
  simple: result({ simple: true, artifacts: [file('a3', 'simple', 'noi-quy-nha-kho.en-simple.vi.docx')] }),
};

export const TERMS = [
  { id: 1, source_lang: '', target_lang: 'en', source: 'kho', target: 'warehouse', do_not_translate: false },
  { id: 2, source_lang: '', target_lang: 'vi', source: 'Party A', target: 'Bên A', do_not_translate: false },
  { id: 3, source_lang: '', target_lang: 'vi', source: 'Samsung SmartThings Wi-Fi Hub thế hệ thứ hai', target: 'Samsung', do_not_translate: true },
];

export const fakeTranslations = (more = {}) => ({
  documents: [],
  result: RESULTS.clean,
  terms: [],
  picked: { token: 'token', name: 'hop-dong-thue-kho.docx', size: 1_240_000 }, // null: the person cancelled
  saved: 'noi-quy-nha-kho.vi (2).docx',
  text: { text: 'Xin chào anh Hùng.\n\nBên em xin gửi báo giá lắp cửa nhôm, tổng cộng 24.500.000 đ.', source: 'en', failed: [] },
  ...more,
});

export function translateCalls(state) {
  const { translate } = state;
  const move = (id, to) => ((translate.documents.find((one) => one.id === id).state = to), true);
  return {
    'TranslateService.StartText': () => 'text',
    'TranslateService.StopText': () => true,
    'TranslateService.GetText': () => translate.text,
    'TranslateService.PickDocument': () => translate.picked,
    'TranslateService.StartDocument': (_token, { source, target }) => {
      const id = `new-${translate.documents.length}`;
      translate.documents = [item(id, translate.picked.name, 'queued', { source, target, created_at: new Date().toISOString() }), ...translate.documents];
      return id;
    },
    'TranslateService.ListDocuments': () => translate.documents,
    'TranslateService.GetDocument': () => translate.result,
    // The document in work stops only after its paragraph, which the checks tell by an event.
    'TranslateService.Pause': (id) => translate.documents.find((one) => one.id === id).state === 'running' || move(id, 'paused'),
    'TranslateService.Resume': (id) => move(id, 'queued'),
    'TranslateService.Cancel': (id) => move(id, 'cancelled'),
    'TranslateService.Delete': (id) => ((translate.documents = translate.documents.filter((one) => one.id !== id)), true),
    'TranslateService.OpenResult': () => true,
    'TranslateService.SaveResult': () => translate.saved,
    'TranslateService.ListTerms': () => translate.terms,
    'TranslateService.SaveTerm': (term) => {
      const saved = { ...term, id: 100 + translate.terms.length, target: term.do_not_translate ? term.source : term.target };
      translate.terms = [...translate.terms, saved];
      return saved;
    },
    'TranslateService.DeleteTerm': (id) => ((translate.terms = translate.terms.filter((one) => one.id !== id)), true),
  };
}
