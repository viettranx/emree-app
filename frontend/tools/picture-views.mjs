// The states of the pages for pictures for check-screens.mjs: name, what differs on the Go side, how to get there.
import { BAG, coffees, CUP, drawing, editPack, fakePictures, GREEN, JOINED, moving, OLD, pack } from './fake-pictures.mjs';

const open = (name) => (page) => page.getByRole('button', { name }).click();
const make = open(/^Tạo ảnh cho bài đăng/);
const edit = open(/^Sửa ảnh theo mô tả/);
const chosen = async (page) => {
  await edit(page);
  await page.getByRole('textbox', { name: 'Bạn muốn sửa gì?' }).fill('Đổi túi sang màu xanh rêu, giữ nguyên nền');
};
const result = async (page) => {
  await edit(page);
  await page.getByRole('button', { name: /^(Đổi|Đặt) túi/ }).click();
};
const words = async (page) => {
  await make(page);
  await page.getByRole('button', { name: 'Thêm chữ' }).first().click();
  await page.getByRole('textbox', { name: 'Nội dung' }).fill('Cà phê sáng, giảm 20%');
};
const Z = pack().id;
const drawn = { pictures: fakePictures({ make: { drawings: [...coffees(), ...OLD] } }) };
const small = 'Cần card';

export const PICTURE_VIEWS = [
  ['start-no-pictures', { pictures: fakePictures({ make: { pack: pack({ id: '' }) }, edit: { pack: editPack({ id: '' }) } }) }, (page) => page.getByText('Video quảng cáo quần áo').scrollIntoViewIfNeeded()],
  ['make-image', { pictures: fakePictures() }, make],
  ['make-image-get', { pictures: fakePictures({ make: { pack: pack({ ready: false }) } }) }, make],
  ['make-image-getting', { pictures: fakePictures({ make: { pack: pack({ ready: false, download: moving(Z, pack().size, 7.1e9) }) } }) }, make],
  ['make-image-unpacking', { pictures: fakePictures({ make: { pack: pack({ ready: false, unpacking: true }) } }) }, make],
  ['make-image-broken', { pictures: fakePictures({ make: { pack: pack({ ready: false, broken: true }) } }) }, make],
  ['make-image-locked', { pictures: fakePictures({ make: { fits: false }, edit: { fits: false } }) }, async (page) => { await make(page); await page.getByText(small).waitFor(); }],
  ['make-image-running', { pictures: fakePictures({ make: { drawings: coffees('done', 'done', 'running', 'queued') }, now: { id: 'ai-coffee-3', stage: 'draw', step: 5, of: 8, shown: 5 } }) }, make],
  ['make-image-results', drawn, make],
  ['make-image-english', drawn, async (page) => { await make(page); await page.getByRole('button', { name: /App đã hiểu/ }).click(); }],
  ['make-image-refused', { ...drawn, refuse: { 'PicturesService.Draw': { code: 'picture_refused', message_vi: 'App không tạo ảnh nhạy cảm. Bạn đổi mô tả rồi thử lại nhé.' } } }, async (page) => { await make(page); await page.getByRole('button', { name: 'Vẽ lại' }).click(); await page.getByRole('alert').waitFor(); }],
  ['make-image-real-person', { ...drawn, refuse: { 'PicturesService.Draw': { code: 'picture_real_person', message_vi: 'Mô tả này nhắc tới người có thật.' } } }, async (page) => { await make(page); await page.getByRole('button', { name: 'Vẽ lại' }).click(); await page.getByRole('dialog').waitFor(); }],
  ['make-image-failed', { pictures: fakePictures({ make: { drawings: [drawing('ai-coffee-1', { state: 'failed', code: 'no_memory' })] } }) }, make],
  ['make-image-words', drawn, words],
  ['make-image-words-large', drawn, async (page) => {
    await words(page);
    await page.getByRole('textbox', { name: 'Nội dung' }).fill('Khai trương quán mới, mua một tặng một cả tuần');
    for (const name of ['Dưới', 'Không']) await page.getByRole('radio', { name }).click();
    await page.getByRole('slider', { name: 'Cỡ chữ' }).fill('9.5');
  }],
  ['make-image-words-turned', drawn, async (page) => {
    await words(page);
    const drag = async (grip, x, y) => {
      const at = await page.locator(grip).first().boundingBox();
      await page.mouse.move(at.x + at.width / 2, at.y + at.height / 2);
      await page.mouse.down();
      await page.mouse.move(at.x + at.width / 2 + x, at.y + at.height / 2 + y, { steps: 4 });
      await page.mouse.up();
    };
    await drag('[aria-label^="Khung chữ"]', -40, 120);
    await drag('[data-grip="turn"]', -30, -20);
    await drag('[data-grip="size"]', -30, 10);
  }],
  ['edit-image', { pictures: fakePictures({ photos: [BAG] }) }, chosen],
  ['edit-image-none', { pictures: fakePictures({ edit: { drawings: [GREEN, JOINED] } }) }, edit],
  ['edit-image-join', { pictures: fakePictures({ photos: [BAG, CUP] }) }, edit],
  ['edit-image-get', { pictures: fakePictures({ photos: [BAG], edit: { pack: editPack({ ready: false, accepted: false, shared: false }) } }) }, edit],
  ['edit-image-terms', { pictures: fakePictures({ photos: [BAG], edit: { pack: editPack({ ready: false, accepted: false, shared: false }) } }) }, async (page) => { await edit(page); await page.getByRole('button', { name: 'Tải về' }).click(); }],
  ['edit-image-locked', { pictures: fakePictures({ edit: { fits: false } }) }, edit],
  ['edit-image-rights', { pictures: fakePictures({ photos: [BAG] }) }, async (page) => { await chosen(page); await page.getByRole('button', { name: 'Sửa ảnh', exact: true }).click(); }],
  ['edit-image-running', { pictures: fakePictures({ edit: { drawings: [{ ...GREEN, state: 'running' }] }, now: { id: GREEN.id, stage: 'load', step: 0, of: 0, shown: 0 } }) }, edit],
  ['edit-image-done', { pictures: fakePictures({ edit: { drawings: [GREEN] } }) }, result],
  ['edit-image-joined', { pictures: fakePictures({ edit: { drawings: [JOINED] } }) }, result],
];
