// Knowledge sets for the fake Go side. Everything in them is made up.
const day = (back, hour = 9) => {
  const at = new Date();
  at.setDate(at.getDate() - back);
  at.setHours(hour, 14, 0, 0);
  return at.toISOString();
};
const set = (id, name, about, sources, updated_at) => ({ id, name, about, sources, created_at: day(40), updated_at });
const source = (id, name, size, reason_vi = '') => ({ id, name, size, pieces: reason_vi ? 0 : 12, error: reason_vi ? 'file' : '', reason_vi, created_at: day(3) });

export const LONG_SET = 'Hồ sơ nghiệm thu công trình nhà kho Bình Dương giai đoạn hai và các phụ lục hợp đồng đi kèm của bảy nhà thầu';
const LONG_FILE = 'Hợp đồng thuê kho Bình Dương giai đoạn hai, bản sửa lần ba ngày 12 tháng 12, có chữ ký hai bên.docx';

const SETS = [
  set('kho', 'Vận hành kho', 'Giao hàng, nhân sự kho, kiểm kê', 4, day(0)),
  set('khach', 'Khách hàng lớn', 'Hợp đồng, thoả thuận, người liên hệ', 13, day(1)),
  set('dai', LONG_SET, 'Theo dõi việc bàn giao: biên bản từng đợt, danh sách lỗi cần sửa, bảo lãnh, bảo hành và các mốc thanh toán còn lại với từng nhà thầu cho tới khi quyết toán xong toàn bộ.', 128, '2025-12-15T09:14:00+07:00'),
  set('trong', 'Dự án cửa hàng Quận 7', '', 0, day(9)),
];
const SOURCES = {
  kho: [
    source('s1', 'quy-trinh-giao-hang.docx', 48_200),
    source('s2', 'bang-ke-kho-thang-12.xlsx', 212_000),
    source('s3', LONG_FILE, 1_840_000),
    source('s4', 'noi-quy-ca-toi.pdf', 640_000),
  ],
};
export const UNREAD = [
  source('b1', 'so-do-kho.pdf', 3_200_000, 'Tệp này có mật khẩu, hoặc là Word, Excel đời cũ (.doc, .xls). Bạn bỏ mật khẩu hoặc lưu lại thành .docx, .xlsx rồi thử lại nhé.'),
  source('b2', 'bien-ban-cu.txt', 9_400, 'Tệp này bị hỏng nên app không đọc được.'),
];

const hit = (piece, id, name, place, text) => ({ piece, source: id, name, place, text });
const HITS = [
  hit(1, 's1', 'quy-trinh-giao-hang.docx', 'Xác nhận đơn', '## Xác nhận đơn\nTừ ngày 24/12, nhân viên kho gọi khách xác nhận địa chỉ trước khi đi giao. Gọi hai lần không được thì nhắn tin và chuyển đơn sang buổi sau.\nAnh Minh phụ trách việc này và ghi lại kết quả vào sổ giao hàng mỗi cuối ngày.'),
  hit(2, 's4', 'noi-quy-ca-toi.pdf', 'trang 2, Giao hàng buổi tối', 'Đơn giao trong nội thành phải rời kho trước 17 giờ. Đơn tới sau giờ đó chuyển sang sáng hôm sau, trừ khi khách đã xác nhận nhận hàng buổi tối.'),
  hit(3, 's3', LONG_FILE, 'Điều 7. Trách nhiệm của bên thuê trong việc giao nhận hàng hoá', 'Bên thuê tự chịu trách nhiệm về hàng hoá kể từ khi rời khỏi cổng kho. Bên cho thuê bố trí bãi đỗ cho tối đa ba xe tải cùng lúc trong giờ hành chính, ngoài giờ thì hai bên báo trước cho nhau ít nhất một ngày. Khi thay đổi nơi nhận, bên thuê gửi văn bản để hai bên xác nhận lại địa chỉ và thời gian giao nhận trước khi xe vào kho.'),
];
export const REPLIES = {
  found: { found: true, text: 'Từ ngày 24/12, nhân viên kho gọi khách xác nhận địa chỉ trước khi đi giao. [1] Gọi hai lần không được thì nhắn tin và chuyển đơn sang buổi sau. [1]\n- Đơn trong nội thành rời kho trước 17 giờ. [2]\n- Đổi nơi nhận thì hai bên xác nhận lại bằng văn bản. [3]', sources: HITS, dropped: 0 },
  dropped: { found: true, text: 'Anh Minh phụ trách việc gọi khách xác nhận địa chỉ. [1]', sources: HITS.slice(0, 1), dropped: 2 },
  nothing: { found: false, text: '', sources: [], dropped: 0 },
};

export const fakeKnowledge = (more = {}) => ({
  sets: SETS,
  sources: SOURCES,
  replies: [REPLIES.found], // one after the other; the last one stays
  hits: HITS,
  added: { sources: [source('n1', 'bao-gia-ke-sat.pdf', 330_000), source('n2', 'danh-sach-ca-lam.csv', 8_100), UNREAD[1]], known: ['quy-trinh-giao-hang.docx'] }, // null: the person cancelled
  ...more,
});

/** After these Go says that something is different now. */
export const CHANGES_KNOWLEDGE = new Set(['Create', 'Rename', 'Delete', 'Drop', 'AddFiles'].map((name) => `KnowledgeService.${name}`));

export function knowledgeCalls(state) {
  const knowledge = { ...state.knowledge }; // a view is opened several times, each time as it was
  let asked = 0;
  const change = (id, to) => (knowledge.sets = knowledge.sets.map((one) => (one.id === id ? { ...one, ...to } : one)));
  const keep = (id, sources) => {
    knowledge.sources = { ...knowledge.sources, [id]: sources };
    change(id, { sources: sources.length, updated_at: new Date().toISOString() });
  };
  return {
    'KnowledgeService.List': () => knowledge.sets,
    'KnowledgeService.Create': (name, about) => {
      const made = set('moi', name, about, 0, new Date().toISOString());
      knowledge.sets = [made, ...knowledge.sets];
      return made;
    },
    'KnowledgeService.Rename': (id, name, about) => (change(id, { name, about }), true),
    'KnowledgeService.Delete': (id) => ((knowledge.sets = knowledge.sets.filter((one) => one.id !== id)), true),
    'KnowledgeService.Sources': (id) => knowledge.sources[id] ?? [],
    'KnowledgeService.AddFiles': (id) => {
      if (knowledge.added) keep(id, [...knowledge.added.sources, ...(knowledge.sources[id] ?? [])]);
      return knowledge.added;
    },
    'KnowledgeService.Drop': (id, gone) => (keep(id, knowledge.sources[id].filter((one) => one.id !== gone)), true),
    'KnowledgeService.Open': (id) => (state.opened.push(id), true),
    'KnowledgeService.Search': (_id, text) => (/khong co/.test(text) ? [] : knowledge.hits),
    'KnowledgeService.Ask': () => knowledge.replies[Math.min(asked++, knowledge.replies.length - 1)],
  };
}
