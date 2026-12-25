import { expect, test } from 'vitest';
import { plainMath } from './plain-math';

test('sums of a model are written with the signs people use', () => {
  for (const [from, to] of [
    ['Tiền: $1.250.000 \\times 50 = 62.500.000$ VNĐ', 'Tiền: 1.250.000 × 50 = 62.500.000 VNĐ'],
    ['90 phút $\\rightarrow$ 10:30', '90 phút → 10:30'],
    ['$$\\frac{62.500.000 \\times 8}{100} = 5.000.000$$', '(62.500.000 × 8)/100 = 5.000.000'],
    ['\\(20 \\text{ m}^2\\) và $8\\%$', '20 m² và 8%'],
  ]) expect(plainMath(from!)).toBe(to);
});

test('prices, code and what it does not know stay as they are', () => {
  for (const text of ['Giá $50 và $60', 'từ $5-$10 tới $7', '`$a = $b + 1$`', '```\n$x = \\times$\n```', '$\\foo{1} = 2$', 'C:\\to\\file']) expect(plainMath(text)).toBe(text);
});
