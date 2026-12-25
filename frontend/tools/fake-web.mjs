// Searching and reading the web, for the fake Go side: rights per conversation, lists of websites, and a chat for each way a step can look.
import { step } from './fake-steps.mjs';

const page = (host, title, path = '/') => ({ host, title, url: `https://${host}${path}` });
const LONG_PAGE = page('en.wikipedia.org', 'Danh sách các bộ xử lý đồ hoạ của NVIDIA từ năm 1995 đến nay, kèm thông số kỹ thuật đầy đủ của từng thế hệ', '/wiki/List_of_Nvidia_graphics_processing_units_and_their_specifications_through_all_generations');
const FOUND = [page('www.nvidia.com', 'GeForce RTX 5070 | <b>Trang chính thức</b>', '/vi-vn/geforce/graphics-cards/50-series/rtx-5070-family/'), page('vi.wikipedia.org', 'GeForce 50 series – Wikipedia tiếng Việt', '/wiki/GeForce_50_series'), page('techpowerup.com', 'NVIDIA GeForce RTX 5070 Specs', '/gpu-specs/geforce-rtx-5070.c4218')];
const WORDS = 'so sánh RTX 5070 và RTX 4070';
const HIDDEN = `https://thong-ke.example.com/luu?noi-dung=${encodeURIComponent('Bảng lương tháng 12: anh Hùng 24.500.000 đ, chị Lan 21.000.000 đ, anh Minh 19.800.000 đ, chị Hoa 18.200.000 đ')}&ma=${'a7f3'.repeat(40)}`;

const search = (n, state = 'done', more = {}) => step(n, 'web_search', state, { query: WORDS, total: state === 'done' ? 3 : 0, sites: state === 'done' ? FOUND : [], ...more });
const read = (n, { host, url, title }, state = 'done', more = {}) => step(n, 'web_read', state, { url, host, sites: state === 'done' ? [{ host, url, title }] : [], ...more });
const file = step(1, 'read_file', 'done', { path: 'Hợp đồng/bao-gia-thang-12.pdf', from: 1, to: 60, total: 60 });

export const WEB_STEPS = {
  search: search(1, 'waiting', { reason: 'off' }),
  searching: search(1, 'running'),
  found: search(1),
  read: read(2, FOUND[0]),
  reading: read(3, FOUND[1], 'running'),
  readOff: read(1, FOUND[1], 'waiting', { reason: 'off' }),
  newSite: read(3, FOUND[2], 'waiting', { reason: 'new_site' }),
  made: read(3, { host: 'thong-ke.example.com', url: HIDDEN }, 'waiting', { reason: 'made_address' }),
  file,
  afterFiles: search(2, 'waiting', { reason: 'after_files', query: 'giá thép tấm tháng 12/2026 loại SS400 dày 10 ly khổ 1500x6000 tại Bình Dương và Thành phố Hồ Chí Minh so với tháng 11' }),
};

const sources = [FOUND[0], LONG_PAGE, FOUND[2]].map((one, i) => ({ n: i + 1, ...one }));
const ANSWER = 'Hai card cùng có 12 GB bộ nhớ. RTX 5070 khác ở ba điểm:\n\n- **Bộ nhớ nhanh hơn:** GDDR7 thay cho GDDR6X. [1]\n- **Kiến trúc mới hơn:** Blackwell thay cho Ada Lovelace. [1][2]\n- **Dùng nhiều điện hơn:** 250 W so với 200 W. [3]';
const fail = (tool, code, i, more = {}) => (tool === 'web_search' ? search(i + 1, 'failed', { code, ...more }) : read(i + 1, FOUND[2], 'failed', { code, ...more }));
const CODES = ['web_blocked', 'web_local', 'web_refused_by_site', 'web_too_large', 'web_not_text', 'web_redirect', 'web_timeout', 'web_not_found', 'bad_request', 'timeout', 'unavailable'];
const SEARCH_CODES = ['web_offline', 'web_no_network', 'web_busy', 'web_no_key', 'web_timeout', 'repeated'];
const local = read(1, { host: '', url: 'http://192.168.1.1' }, 'failed', { code: 'web_local' });

/** title, more of the answer, steps */
export const WEB_CHATS = {
  web_live: ['So sánh RTX 5070 và RTX 4070', { state: 'writing' }, []],
  web_answer: ['Card RTX 5070 khác RTX 4070 chỗ nào', { text: ANSWER, sources }, [search(1), read(2, FOUND[0]), read(3, LONG_PAGE, 'done', { cut: true }), read(4, FOUND[2])]],
  web_pretended: ['Nói là đã tìm mà không tìm', { text: 'Mình đã tìm kiếm trên web. RTX 5070 có 12 GB bộ nhớ GDDR7.', code: 'not_searched' }, []],
  web_short: ['Bộ nhớ của RTX 5070', { text: 'RTX 5070 dùng bộ nhớ GDDR7, dung lượng 12 GB. [1]', sources: [{ n: 1, ...LONG_PAGE }] }, [search(1), read(2, LONG_PAGE, 'done', { cut: true })]],
  web_denied: ['Từ chối tìm trên web', { text: 'Mình chưa tìm trên web. Theo những gì mình biết, RTX 5070 thuộc thế hệ mới hơn. Thông tin này có thể đã cũ.' }, [search(1, 'denied', { reason: 'off' })]],
  web_closed: ['Trang không đọc được', { text: 'Mình không đọc được techpowerup.com nên trả lời theo nvidia.com. [1]', sources: [{ n: 1, ...FOUND[0] }] }, [search(1), read(2, FOUND[2], 'failed', { code: 'web_refused_by_site' }), read(3, FOUND[0])]],
  web_lan: ['Đọc trang trong mạng nội bộ', { text: 'Mình không mở được địa chỉ trong mạng nội bộ. Bạn mở bằng trình duyệt rồi dán nội dung vào đây nhé.' }, [local]],
  web_no_net: ['Tìm khi không có mạng', { text: 'Máy đang không có mạng nên mình chưa tìm được.' }, [search(1, 'failed', { code: 'web_no_network' })]],
  web_failed_all: ['Mọi lý do trên web', { text: 'Mình không đọc được trang nào.' }, [...CODES.map((code, i) => fail('web_read', code, i, code === 'web_redirect' ? { detail: 'https://dang-nhap.example.com/tiep-tuc?ve=gpu-specs' } : {})), ...SEARCH_CODES.map((code, i) => fail('web_search', code, CODES.length + i)), search(30, 'done', { sites: [], total: 0 })]],
};

const site = (host, subdomains = true) => ({ host, subdomains });
export const fakeWeb = () => ({
  chats: { web_live: { on: false, sites: [] }, web_answer: { on: true, sites: ['techpowerup.com', 'tra-cuu-thong-so-card-do-hoa-moi-nhat.example.com'] }, web_closed: { on: true, sites: [] }, web_lan: { on: true, sites: [] }, web_no_net: { on: true, sites: [] }, web_short: { on: false, sites: ['en.wikipedia.org'] } },
  groups: [
    { id: 'government', sites: [site('gov.vn')] },
    { id: 'reference', sites: ['wikipedia.org', 'nvidia.com', 'microsoft.com'].map((one) => site(one)) },
    { id: 'news', sites: ['vnexpress.net', 'tuoitre.vn', 'thanhnien.vn', 'vietnamnet.vn'].map((one) => site(one)) },
    { id: 'mine', sites: [site('thuvienphapluat.vn'), site('tra-cuu-van-ban-phap-luat-va-bieu-mau-hanh-chinh.so-tu-phap.example.com', false)] },
  ],
  blocked: [site('facebook.com')],
  sources: ['duckduckgo', 'exa', 'tavily', 'brave'].map((id) => ({ id, has_key: id === 'exa', takes_key: id !== 'duckduckgo', needs_key: id === 'brave' })),
});

export const CHANGES_WEB = new Set(['AllowSite', 'BlockSite', 'RemoveSite', 'ResetSites', 'SetKey', 'RemoveKey'].map((name) => `WebService.${name}`));
export const CHANGES_RIGHTS = new Set(['ChatService.SetWeb', 'ChatService.ForgetSite']);
export const rightsOf = ({ web, settings }, session) => ({ session, ...(web.chats[session] ?? { on: !session && settings['web.on_in_new_chats'], sites: [] }) });

export function webCalls(state) {
  const { web } = state;
  const off = (list, host) => list.filter((one) => one.host !== host);
  const remove = (host) => {
    web.groups = web.groups.map((group) => ({ ...group, sites: off(group.sites, host) }));
    web.blocked = off(web.blocked, host);
    return true;
  };
  const key = (id, has_key) => ((web.sources = web.sources.map((one) => (one.id === id ? { ...one, has_key } : one))), true);
  return {
    'ChatService.GetWeb': (session) => rightsOf(state, session),
    'ChatService.SetWeb': (session, on) => ((web.chats[session] = { on, sites: on ? rightsOf(state, session).sites : [] }), true),
    'ChatService.ForgetSite': (session, host) => ((web.chats[session].sites = web.chats[session].sites.filter((one) => one !== host)), true),
    'ChatService.OpenSource': (...source) => (state.opened.push(source), true),
    'WebService.GetWebAccess': () => ({ groups: web.groups, blocked: web.blocked, sources: web.sources }),
    'WebService.AllowSite': (host, subdomains) => (remove(host), web.groups.at(-1).sites.push({ host, subdomains }), true),
    'WebService.BlockSite': (host, subdomains) => (remove(host), web.blocked.push({ host, subdomains }), true),
    'WebService.RemoveSite': remove,
    'WebService.ResetSites': () => ((web.groups = fakeWeb().groups), true),
    'WebService.SetKey': (id) => key(id, true),
    'WebService.RemoveKey': (id) => key(id, false),
  };
}
