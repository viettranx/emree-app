import { render } from '@testing-library/react';
import { expect, test } from 'vitest';
import { Doubts } from './doubted';
import { TextBubble } from './text-bubble';

const marked = (text: string, ...doubts: string[]) =>
  [...render(<Doubts value={doubts}><TextBubble text={text} /></Doubts>).container.querySelectorAll('[data-tip]')].map((one) => one.textContent);

test.each<[string, string[], string[]]>([
  ['Phí: **2,5 triệu đồng**, cọc 135 triệu', ['2,5 triệu'], ['2,5 triệu']],
  ['Còn 711.000 đ, không phải 1.711.000 hay 711.0001', ['711.000'], ['711.000']],
  ['45 cái, 45 triệu, 45%, 145, 45,5 và 45.', ['45'], ['45', '45']],
  ['Ngày 12/3, không phải 12/3/2026 hay 2/12/3', ['12/3'], ['12/3']],
  ['Ngày 12  tháng 4', ['12 tháng 4'], ['12  tháng 4']],
  ['| Món | Giá |\n|---|---|\n| Trà | 30.000 |\n\n- Tổng 30.000 [1]', ['30.000'], ['30.000', '30.000']],
  ['Giá (30.000) a+b', [], []],
])('only the doubted figure is marked in %s', (text, doubts, want) => {
  expect(marked(text, ...doubts)).toEqual(want);
});

test('the words stay as they were', () => {
  const { container } = render(<Doubts value={['300.000', '8%']}><TextBubble text="Cộng 300.000 đ, giảm 8% là xong." /></Doubts>);
  expect(container.textContent).toBe('Cộng 300.000 đ, giảm 8% là xong.');
});
