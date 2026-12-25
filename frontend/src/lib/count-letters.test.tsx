import { expect, test } from 'vitest';
import { countLetters, lettersOver } from './count-letters';

test('letters are counted as Go counts them: whole signs, without the space around', () => {
  expect(countLetters('  Trợ lý 🐧\n')).toBe(8);
  expect(lettersOver('🐧'.repeat(40), 40)).toBe(0);
  expect(lettersOver('🐧'.repeat(43), 40)).toBe(3);
});
